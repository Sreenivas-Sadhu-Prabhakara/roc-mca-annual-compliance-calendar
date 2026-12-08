package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/roc-mca-annual-compliance-calendar/internal/mca"
)

//go:embed web
var webFiles embed.FS

// maxBodyBytes caps every request body. The interface never sends anything
// large — the biggest thing it posts is one entity.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another
	// tab from reading somebody's client list.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/portfolio", s.handlePortfolio)
	s.mux.HandleFunc("GET /api/agenda", s.handleAgenda)
	s.mux.HandleFunc("GET /api/calendar", s.handleCalendar)
	s.mux.HandleFunc("GET /api/calendar.csv", s.handleCalendarCSV)
	s.mux.HandleFunc("GET /api/agenda.csv", s.handleAgendaCSV)
	s.mux.HandleFunc("GET /api/entities.csv", s.handleEntitiesCSV)
	s.mux.HandleFunc("GET /api/agenda.ics", s.handleAgendaICS)

	s.mux.HandleFunc("PUT /api/entity", s.handlePutEntity)
	s.mux.HandleFunc("DELETE /api/entity", s.handleDeleteEntity)
	s.mux.HandleFunc("PUT /api/filing", s.handlePutFiling)
	s.mux.HandleFunc("DELETE /api/filing", s.handleDeleteFiling)
	s.mux.HandleFunc("PUT /api/checklist", s.handlePutChecklist)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
}

// ---------- reads ----------

// entityView is an entity plus the years the interface can offer for it, which
// the page would otherwise have to work out for itself from the incorporation
// date — a second copy of the financial-year rules waiting to drift.
type entityView struct {
	mca.Entity
	FYLabels  []string `json:"fyLabels"`
	DefaultFY string   `json:"defaultFY"`
	FirstFY   mca.FY   `json:"firstFY"`
}

type rateView struct {
	Form     mca.FormCode `json:"form"`
	Rate     mca.Paise    `json:"rate"`
	Default  mca.Paise    `json:"default"`
	Model    mca.FeeKind  `json:"model"`
	Note     string       `json:"note"`
	Override bool         `json:"override"`
}

type stateResponse struct {
	Today    mca.Date     `json:"today"`
	DataFile string       `json:"dataFile"`
	Practice mca.Practice `json:"practice"`
	Tiers    mca.Tiers    `json:"tiers"`
	Entities []entityView `json:"entities"`
	Forms    []mca.Form   `json:"forms"`
	Kinds    []kindInfo   `json:"kinds"`
	Rates    []rateView   `json:"rates"`
	Defaults defaultsInfo `json:"defaults"`
}

type kindInfo struct {
	Code  mca.EntityKind `json:"code"`
	Label string         `json:"label"`
}

type defaultsInfo struct {
	Tiers          []int `json:"tiers"`
	AgendaDays     int   `json:"agendaDays"`
	PortfolioYears int   `json:"portfolioYears"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := stateResponse{
		Today:    mca.Today(),
		DataFile: s.store.Path(),
		Forms:    mca.AllForms(),
		Entities: []entityView{},
		Rates:    []rateView{},
		Defaults: defaultsInfo{
			Tiers:          mca.DefaultTiers().Days(),
			AgendaDays:     mca.DefaultAgendaDays,
			PortfolioYears: mca.PortfolioYears,
		},
	}
	for _, k := range mca.AllKinds() {
		out.Kinds = append(out.Kinds, kindInfo{Code: k, Label: k.Label()})
	}

	s.store.Read(func(register *mca.Register) {
		out.Practice = register.Practice
		out.Tiers = register.Tiers
		for _, e := range register.Entities {
			view := entityView{Entity: e, FYLabels: register.FYLabels(e, asOf), FirstFY: mca.FirstFY(e)}
			if closed, ok := mca.LastClosedFY(e, asOf); ok {
				view.DefaultFY = closed.Label()
			} else if current, ok := mca.CurrentFY(e, asOf); ok {
				view.DefaultFY = current.Label()
			}
			out.Entities = append(out.Entities, view)
		}
		for _, form := range out.Forms {
			override, set := register.Rates[form.Code]
			rate := form.DefaultFee
			if set {
				rate = override
			}
			out.Rates = append(out.Rates, rateView{
				Form: form.Code, Rate: rate, Default: form.DefaultFee,
				Model: form.FeeKind, Note: form.FeeNote, Override: set,
			})
		}
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePortfolio(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out mca.Portfolio
	s.store.Read(func(register *mca.Register) { out = register.BuildPortfolio(asOf) })
	writeJSON(w, http.StatusOK, out)
}

type agendaResponse struct {
	AsOf   mca.Date   `json:"asOf"`
	Within int        `json:"within"`
	Items  []mca.Item `json:"items"`
	Counts mca.Counts `json:"counts"`
}

func (s *Server) handleAgenda(w http.ResponseWriter, r *http.Request) {
	out, err := s.agenda(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) agenda(r *http.Request) (agendaResponse, error) {
	asOf, err := asOfParam(r)
	if err != nil {
		return agendaResponse{}, err
	}
	within := mca.DefaultAgendaDays
	if raw := strings.TrimSpace(r.URL.Query().Get("within")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 || parsed > 3650 {
			return agendaResponse{}, fmt.Errorf("%q is not a number of days to look ahead", raw)
		}
		within = parsed
	}
	out := agendaResponse{AsOf: asOf, Within: within, Items: []mca.Item{}}
	s.store.Read(func(register *mca.Register) {
		out.Items = append(out.Items, register.Agenda(asOf, within)...)
	})
	out.Counts = mca.Summarise(out.Items)
	return out, nil
}

func (s *Server) handleCalendar(w http.ResponseWriter, r *http.Request) {
	cal, err := s.calendar(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, cal)
}

func (s *Server) calendar(r *http.Request) (mca.Calendar, error) {
	asOf, err := asOfParam(r)
	if err != nil {
		return mca.Calendar{}, err
	}
	query := r.URL.Query()
	entity := strings.TrimSpace(query.Get("entity"))
	if entity == "" {
		return mca.Calendar{}, fmt.Errorf("name the entity whose calendar you want")
	}
	var out mca.Calendar
	var buildErr error
	s.store.Read(func(register *mca.Register) {
		out, buildErr = register.Calendar(entity, query.Get("fy"), asOf)
	})
	return out, buildErr
}

func (s *Server) handleCalendarCSV(w http.ResponseWriter, r *http.Request) {
	cal, err := s.calendar(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="compliance-calendar.csv"`)
	// The status line goes out with the first byte, so a write that fails
	// part-way can only stop. Nothing is lost: an export does not touch the
	// data file and the user simply downloads it again.
	_ = mca.WriteCalendarCSV(w, cal)
}

func (s *Server) handleAgendaCSV(w http.ResponseWriter, r *http.Request) {
	out, err := s.agenda(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="compliance-calendar.csv"`)
	_ = mca.WriteItemsCSV(w, out.Items, "")
}

func (s *Server) handleEntitiesCSV(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="entity-register.csv"`)
	s.store.Read(func(register *mca.Register) {
		_ = mca.WriteEntitiesCSV(w, register.Entities, asOf)
	})
}

func (s *Server) handleAgendaICS(w http.ResponseWriter, r *http.Request) {
	out, err := s.agenda(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	remind := mca.DefaultUrgentDays
	s.store.Read(func(register *mca.Register) { remind = register.Tiers.UrgentDays })
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="compliance-calendar.ics"`)
	_ = mca.WriteCalendarICS(w, out.Items, remind)
}

// ---------- writes ----------

func (s *Server) handlePutEntity(w http.ResponseWriter, r *http.Request) {
	var in mca.Entity
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved mca.Entity
	if err := s.store.Write(func(register *mca.Register) error {
		var err error
		saved, err = register.PutEntity(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteEntity(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("name the entity to remove"))
		return
	}
	if err := s.store.Write(func(register *mca.Register) error {
		if !register.RemoveEntity(id) {
			return fmt.Errorf("there is no entity %q on the register", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

func (s *Server) handlePutFiling(w http.ResponseWriter, r *http.Request) {
	var in mca.Filing
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved mca.Filing
	if err := s.store.Write(func(register *mca.Register) error {
		var err error
		saved, err = register.PutFiling(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteFiling(w http.ResponseWriter, r *http.Request) {
	key, err := filingKeyFromQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *mca.Register) error {
		if !register.RemoveFiling(key) {
			return fmt.Errorf("nothing is recorded against %s for %s", key.Form, key.Period)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"cleared": string(key.Form), "period": key.Period})
}

type checklistRequest struct {
	Entity string       `json:"entity"`
	Form   mca.FormCode `json:"form"`
	Period string       `json:"period"`
	Index  int          `json:"index"`
	Done   bool         `json:"done"`
}

func (s *Server) handlePutChecklist(w http.ResponseWriter, r *http.Request) {
	var in checklistRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	key := mca.FilingKey{Entity: in.Entity, Form: in.Form, Period: in.Period}
	var saved mca.Filing
	if err := s.store.Write(func(register *mca.Register) error {
		if err := register.SetChecklistItem(key, in.Index, in.Done); err != nil {
			return err
		}
		saved, _ = register.FindFiling(key)
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type settingsRequest struct {
	Practice *mca.Practice              `json:"practice"`
	Tiers    *mca.Tiers                 `json:"tiers"`
	Rates    map[mca.FormCode]mca.Paise `json:"rates"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *mca.Register) error {
		if in.Tiers != nil {
			if err := in.Tiers.Validate(); err != nil {
				return err
			}
			register.Tiers = in.Tiers.Normalise()
		}
		if in.Practice != nil {
			register.Practice = *in.Practice
		}
		for code, rate := range in.Rates {
			form, known := mca.FormByCode(code)
			if !known {
				return fmt.Errorf("%q is not a form this tool tracks", code)
			}
			if rate < 0 {
				return fmt.Errorf("a rate for %s cannot be negative", code)
			}
			if rate > mca.MaxPaise {
				return fmt.Errorf("a rate of %s for %s is larger than this tool will work with", rate, code)
			}
			// Putting the rate back to the shipped default removes the
			// override, so a later correction to the default reaches the user.
			if rate == form.DefaultFee {
				delete(register.Rates, code)
				continue
			}
			register.Rates[code] = rate
		}
		register.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

// asOfParam reads the day being asked about. The interface normally leaves it
// off and gets today, but it can be set to look ahead — "where will we be on
// the 30th of September?" — or back.
func asOfParam(r *http.Request) (mca.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return mca.Today(), nil
	}
	parsed, err := mca.ParseDate(raw)
	if err != nil {
		return mca.Date{}, err
	}
	if parsed.Zero() {
		return mca.Today(), nil
	}
	return parsed, nil
}

func filingKeyFromQuery(r *http.Request) (mca.FilingKey, error) {
	query := r.URL.Query()
	entity := strings.TrimSpace(query.Get("entity"))
	if entity == "" {
		return mca.FilingKey{}, fmt.Errorf("name the entity")
	}
	form, err := mca.ParseFormCode(query.Get("form"))
	if err != nil {
		return mca.FilingKey{}, err
	}
	period := strings.TrimSpace(query.Get("period"))
	if period == "" {
		return mca.FilingKey{}, fmt.Errorf("name the period")
	}
	return mca.FilingKey{Entity: entity, Form: form, Period: period}, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
