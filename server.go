package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/dupadesk-dpwh-detailed-estimate-builder/internal/dupa"
)

// maxBodyBytes caps every request body. A pay-item library of a few hundred
// items is well inside this.
const maxBodyBytes = 8 << 20 // 8 MiB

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
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/abstract", s.handleAbstract)
	s.mux.HandleFunc("GET /api/analysis", s.handleAnalysis)
	s.mux.HandleFunc("GET /api/abstract.txt", s.handleAbstractText)
	s.mux.HandleFunc("GET /api/abstract.csv", s.handleAbstractCSV)
	s.mux.HandleFunc("GET /api/pay-items.json", s.handleExportLibrary)

	s.mux.HandleFunc("PUT /api/pay-item", s.handlePutPayItem)
	s.mux.HandleFunc("DELETE /api/pay-item", s.handleDeletePayItem)
	s.mux.HandleFunc("PUT /api/pay-item/verified", s.handleVerifyPayItem)
	s.mux.HandleFunc("PUT /api/library", s.handlePutLibrarySettings)
	s.mux.HandleFunc("POST /api/pay-items.json", s.handleImportLibrary)

	s.mux.HandleFunc("PUT /api/ceiling", s.handlePutCeiling)
	s.mux.HandleFunc("DELETE /api/ceiling", s.handleDeleteCeiling)

	s.mux.HandleFunc("PUT /api/estimate", s.handlePutEstimate)
	s.mux.HandleFunc("PUT /api/bill-item", s.handlePutBillItem)
	s.mux.HandleFunc("DELETE /api/bill-item", s.handleDeleteBillItem)
}

// ---------- reads ----------

type stateResponse struct {
	DataFile  string          `json:"dataFile"`
	Library   dupa.Library    `json:"library"`
	Ceilings  dupa.Ceilings   `json:"ceilings"`
	Estimate  dupa.Estimate   `json:"estimate"`
	Abstract  dupa.Abstract   `json:"abstract"`
	Readiness dupa.Readiness  `json:"readiness"`
	Notices   noticesResponse `json:"notices"`
}

// noticesResponse carries the three standing statements the interface must show
// on its own face and not only in the README. They come from the Go package so
// there is one copy of each, not a second one in the page that can drift.
type noticesResponse struct {
	Layout   string `json:"layout"`
	Rounding string `json:"rounding"`
	Draft    string `json:"draft"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		DataFile: s.store.Path(),
		Notices: noticesResponse{
			Layout:   dupa.LayoutNotice,
			Rounding: dupa.RoundingNotice,
			Draft:    dupa.DraftStamp,
		},
	}
	s.store.Read(func(d *dupa.Desk) {
		out.Library = d.Library
		out.Ceilings = d.Ceilings
		out.Estimate = d.Estimate
		out.Abstract = d.Abstract()
		out.Readiness = d.Ready()
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAbstract(w http.ResponseWriter, r *http.Request) {
	var out dupa.Abstract
	s.store.Read(func(d *dupa.Desk) { out = d.Abstract() })
	writeJSON(w, http.StatusOK, out)
}

// handleAnalysis prices one pay item for a quantity given on the spot — the
// "what would this item cost" question, asked before the item is in the bill.
func (s *Server) handleAnalysis(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	quantity, err := dupa.ParseQty(query.Get("quantity"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	request := dupa.Request{
		Code:     query.Get("code"),
		Quantity: quantity,
		Unit:     query.Get("unit"),
	}
	var out dupa.Analysis
	s.store.Read(func(d *dupa.Desk) { out = d.Analyse(request) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAbstractText(w http.ResponseWriter, r *http.Request) {
	var abstract dupa.Abstract
	s.store.Read(func(d *dupa.Desk) { abstract = d.Abstract() })
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="dupa.txt"`)
	// The status line goes out with the first byte, so a write that fails
	// part-way can only stop. Nothing is lost: a download does not touch the
	// data file and the estimator simply asks for it again.
	_ = dupa.WriteAbstractText(w, abstract)
}

func (s *Server) handleAbstractCSV(w http.ResponseWriter, r *http.Request) {
	var abstract dupa.Abstract
	s.store.Read(func(d *dupa.Desk) { abstract = d.Abstract() })
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="abstract-of-bid.csv"`)
	_ = dupa.WriteAbstractCSV(w, abstract)
}

// handleExportLibrary hands back the pay-item library on its own, so it can be
// backed up or carried to another machine separately from a live bid.
func (s *Server) handleExportLibrary(w http.ResponseWriter, r *http.Request) {
	var library dupa.Library
	s.store.Read(func(d *dupa.Desk) { library = d.Library })
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="pay-items.json"`)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(library)
}

// ---------- the library ----------

func (s *Server) handlePutPayItem(w http.ResponseWriter, r *http.Request) {
	var in dupa.PayItem
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved dupa.PayItem
	if err := s.store.Write(func(d *dupa.Desk) error {
		var err error
		saved, err = d.Library.Put(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeletePayItem(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if err := s.store.Write(func(d *dupa.Desk) error {
		if !d.Library.Remove(code) {
			return fmt.Errorf("no pay item %q is in your library", code)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": code})
}

type verifyRequest struct {
	Code     string `json:"code"`
	Verified bool   `json:"verified"`
}

// handleVerifyPayItem records that the estimator has checked an item's
// constants against the copy they came from. It is the only thing that moves an
// estimate out of DRAFT, and it is deliberately a separate, explicit action
// rather than a side effect of editing: confirming a figure and typing one are
// different acts.
func (s *Server) handleVerifyPayItem(w http.ResponseWriter, r *http.Request) {
	var in verifyRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved dupa.PayItem
	if err := s.store.Write(func(d *dupa.Desk) error {
		item, found := d.Library.Find(in.Code)
		if !found {
			return fmt.Errorf("no pay item %q is in your library", in.Code)
		}
		item.Verified = in.Verified
		var err error
		saved, err = d.Library.Put(item)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type librarySettingsRequest struct {
	Edition string `json:"edition"`
	Source  string `json:"source"`
}

func (s *Server) handlePutLibrarySettings(w http.ResponseWriter, r *http.Request) {
	var in librarySettingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(d *dupa.Desk) error {
		d.Library.Edition = in.Edition
		d.Library.Source = in.Source
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type importResponse struct {
	Items      int      `json:"items"`
	Unverified []string `json:"unverified"`
	Warnings   []string `json:"warnings"`
}

// handleImportLibrary replaces the whole library from a file the estimator
// built elsewhere. Every item is validated, so a file missing a source or an
// edition is refused rather than loaded unattributed; and every imported item
// comes in UNVERIFIED whatever the file says, because a file cannot confirm
// itself.
func (s *Server) handleImportLibrary(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("that file is too large to import: %w", err))
		return
	}
	var incoming dupa.Library
	if err := json.Unmarshal(body, &incoming); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("that file is not a pay-item library this tool can read: %w", err))
		return
	}
	incoming.Normalise()

	fresh := dupa.Library{Edition: incoming.Edition, Source: incoming.Source, Items: []dupa.PayItem{}}
	out := importResponse{Warnings: []string{}, Unverified: []string{}}
	for _, item := range incoming.Items {
		item.Verified = false
		if _, err := fresh.Put(item); err != nil {
			out.Warnings = append(out.Warnings, err.Error())
			continue
		}
		out.Unverified = append(out.Unverified, item.Code)
	}
	if len(fresh.Items) == 0 && len(out.Warnings) > 0 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("nothing in that file could be loaded: %s", strings.Join(out.Warnings, "; ")))
		return
	}
	if err := s.store.ReplaceLibrary(fresh); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out.Items = len(fresh.Items)
	out.Warnings = append(out.Warnings,
		"Every imported pay item is marked UNVERIFIED, whatever the file said: a file cannot confirm its own constants. Check each one against your own copy of the references and tick it off.")
	writeJSON(w, http.StatusOK, out)
}

// ---------- the ceiling table ----------

func (s *Server) handlePutCeiling(w http.ResponseWriter, r *http.Request) {
	var in dupa.CeilingBracket
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(d *dupa.Desk) error { return d.Ceilings.Put(in) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleDeleteCeiling(w http.ResponseWriter, r *http.Request) {
	upTo, err := dupa.ParsePeso(r.URL.Query().Get("upTo"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(d *dupa.Desk) error {
		if !d.Ceilings.Remove(upTo) {
			return fmt.Errorf("no bracket in your table ends at PHP %s", dupa.FormatPeso(upTo))
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	s.handleState(w, r)
}

// ---------- the estimate ----------

type estimateRequest struct {
	Project        string        `json:"project"`
	Location       string        `json:"location"`
	Reference      string        `json:"reference"`
	PreparedBy     string        `json:"preparedBy"`
	AsOf           string        `json:"asOf"`
	ContractAmount dupa.Centavos `json:"contractAmount"`
	Markups        dupa.Markups  `json:"markups"`
}

func (s *Server) handlePutEstimate(w http.ResponseWriter, r *http.Request) {
	var in estimateRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(string(in.Markups.Base)) != "" {
		if _, err := dupa.ParseMarkupBase(string(in.Markups.Base)); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	if in.Markups.OCMBp < 0 || in.Markups.ProfitBp < 0 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("a markup cannot be negative"))
		return
	}
	if err := dupa.CheckAmount(in.ContractAmount); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.ContractAmount < 0 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("a contract amount cannot be negative"))
		return
	}
	if err := s.store.Write(func(d *dupa.Desk) error {
		d.Estimate.Project = in.Project
		d.Estimate.Location = in.Location
		d.Estimate.Reference = in.Reference
		d.Estimate.PreparedBy = in.PreparedBy
		d.Estimate.AsOf = in.AsOf
		d.Estimate.ContractAmount = in.ContractAmount
		d.Estimate.Markups = in.Markups
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePutBillItem(w http.ResponseWriter, r *http.Request) {
	var in dupa.Request
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(d *dupa.Desk) error {
		_, err := d.Estimate.PutItem(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleDeleteBillItem(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if err := s.store.Write(func(d *dupa.Desk) error {
		if !d.Estimate.RemoveItem(code) {
			return fmt.Errorf("no bill line for pay item %q", code)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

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
