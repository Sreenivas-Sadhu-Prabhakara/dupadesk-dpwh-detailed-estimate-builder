// Command dupadesk-dpwh-detailed-estimate-builder builds a Detailed Unit Price
// Analysis and an abstract of bid for Philippine public-works bidding, and does
// the one thing a spreadsheet keeps getting wrong: it makes the arithmetic
// chain reconcile, end to end, in exact centavos.
//
//	quantity x the pay item's constants
//	  -> labour + equipment + materials = direct cost
//	  -> + OCM + profit                = total cost for the quantity
//	  -> / quantity                    = unit price
//	  -> x quantity                    = extended amount
//	  -> summed                        = the abstract total
//
// Every unit price carries its full derivation, so an estimator asked by a bids
// and awards committee where a figure came from can answer from the sheet.
//
// TWO THINGS THIS TOOL DELIBERATELY DOES NOT KNOW.
//
// It ships NO pay-item constants. The labour, equipment and material constants
// behind a DUPA come from the DPWH standard pay items and cost-estimate
// references — the Blue Book — and this tool cannot verify a single one of them
// against a current issuance. A plausible invented breakdown is the worst thing
// it could produce: a confident, fully derived DUPA that is simply wrong. So the
// pay-item library is a file you fill in from your own copy, and every item in
// it has to say where it came from before it can be saved.
//
// It ships NO OCM or profit ceiling figures. Those are prescribed maximums that
// vary by contract amount and are revised by issuance. You enter the brackets
// from the issuance current for your bid; the tool checks your markups against
// them, says so when one is over, and never quietly reduces your figure to the
// cap or quietly lets it through.
//
// And the sheets it produces use this tool's own working layout. They are NOT
// the DPWH prescribed DUPA form or the prescribed abstract of bid; check the
// columns against the forms in the bidding documents your procuring entity
// issued under RA 9184 before submitting anything.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything in
// a plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, no portal.
package main

import (
	"embed"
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

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./dupadesk-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("dupadesk: %v", err)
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
	out.Printf("DUPAdesk — DPWH detailed estimate builder")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  library   ships empty: load the pay-item constants from your own copy of the references")
	out.Printf("  layout    this tool's own working layout, NOT the DPWH prescribed form")
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
