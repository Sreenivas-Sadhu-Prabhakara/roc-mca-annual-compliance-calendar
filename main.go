// Command roc-mca-annual-compliance-calendar keeps the ROC and MCA annual
// filing calendar of a portfolio of companies and LLPs in one place: every
// obligation each entity owes for each financial year, dated from the entity's
// own facts, with the document checklist for each form and an estimate of what
// each day of delay is adding to the additional fee.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything
// in a plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, and no connection to
// the MCA portal — nothing here is filed for you, and nothing is sent anywhere.
//
// Every rate, period and threshold it uses is editable and labelled. Confirm
// each one against the current Act, Rules and MCA circulars before you give a
// client a number.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./roc-mca-annual-compliance-calendar-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("roc-mca-annual-compliance-calendar: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("ROC/MCA annual compliance calendar")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
