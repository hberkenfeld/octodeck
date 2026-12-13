package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ADIF import and export (Log tab).
//
// Import: QSOs from an ADIF file (e.g. the export of another logger) are
// kept in imported.adi in the settings directory and count for
// worked-before, like the Wavelog QSOs. This is meant for stations without
// Wavelog.
//
// Export: OctoDeck's own QSOs (octodeck.adi), optionally with the imported
// ones, as an ADIF file: all, a date range, or only the QSOs added since
// the last export. Only "all" and "since the last export" move the
// last-export mark; a date-range export does not.

const (
	localLogFile    = "octodeck.adi"
	importedLogFile = "imported.adi"
	exportStateFile = "adif-export.json"
	adifHeader      = "<adif_ver:5>3.1.4 <programid:8>OctoDeck <eoh>\n"
)

// FileDialogs opens the native file dialogs. It is set by main (Wails); an
// empty path means the user cancelled.
type FileDialogs interface {
	OpenFile(title string) (string, error)
	SaveFile(title, filename string) (string, error)
}

var errNoDialogs = errors.New("file dialogs are not available")

// SetFileDialogs sets the native file dialogs (not a binding).
func SetFileDialogs(s *Service, d FileDialogs) {
	s.mu.Lock()
	s.dialogs = d
	s.mu.Unlock()
}

// adifRecord is one record of an ADIF file: its fields and its text.
type adifRecord struct {
	fields map[string]string
	raw    string // "<call:4>... <eor>"
}

var eorRE = regexp.MustCompile(`(?i)<eor>`)

// splitADIF returns the records of an ADIF file with their original text.
func splitADIF(data string) []adifRecord {
	if i := strings.Index(strings.ToLower(data), "<eoh>"); i >= 0 {
		data = data[i+5:]
	}
	var out []adifRecord
	for _, rec := range eorRE.Split(data, -1) {
		f := parseADIFRecords(rec + "<eor>")
		if len(f) != 1 {
			continue
		}
		out = append(out, adifRecord{fields: f[0], raw: strings.TrimSpace(rec) + " <eor>"})
	}
	return out
}

// qsoKey identifies a QSO for duplicate checks: call, band, mode, date and
// start time to the minute.
func qsoKey(f map[string]string) string {
	t := f["time_on"]
	if len(t) > 4 {
		t = t[:4]
	}
	q := logQSOFromADIF(f)
	return q.Call + "|" + q.Band + "|" + q.Mode + "|" + f["qso_date"] + "|" + t
}

// qsoEnd is the QSO's end time "YYYYMMDDHHMMSS" for the last-export mark.
func qsoEnd(f map[string]string) string {
	d, t := f["qso_date_off"], f["time_off"]
	if d == "" || t == "" {
		d, t = f["qso_date"], f["time_on"]
	}
	for len(t) < 6 {
		t += "0"
	}
	return d + t
}

// ImportResult reports an ADIF import.
type ImportResult struct {
	File       string `json:"file"`
	Records    int    `json:"records"`    // QSO records in the file
	Added      int    `json:"added"`      // new QSOs
	Duplicates int    `json:"duplicates"` // already imported or in OctoDeck's log
}

// ExportRequest selects the QSOs to export. From and To are dates
// "YYYY-MM-DD" (UTC, inclusive); empty means open.
type ExportRequest struct {
	SinceLast       bool   `json:"sinceLast"`
	From            string `json:"from"`
	To              string `json:"to"`
	IncludeImported bool   `json:"includeImported"`
}

// ExportResult reports an ADIF export.
type ExportResult struct {
	File string `json:"file"`
	QSOs int    `json:"qsos"`
}

// ADIFState is shown in the Log tab.
type ADIFState struct {
	OwnQSOs      int    `json:"ownQsos"`      // in OctoDeck's log
	ImportedQSOs int    `json:"importedQsos"` // imported from ADIF files
	LastExport   string `json:"lastExport"`   // RFC 3339, "" = never
	LastExportTo string `json:"lastExportTo"` // end of the last exported QSO, RFC 3339
	NewSince     int    `json:"newSince"`     // own QSOs since the last export
}

type exportState struct {
	At   time.Time `json:"at"`
	Mark string    `json:"mark"` // qsoEnd of the last exported QSO
}

var adifFileMu sync.Mutex // imported.adi, adif-export.json

func (s *Service) settingsFile(name string) string {
	return filepath.Join(filepath.Dir(s.configPath), name)
}

func (s *Service) readRecords(name string) []adifRecord {
	if name == localLogFile {
		s.adifMu.Lock()
		defer s.adifMu.Unlock()
	}
	data, err := os.ReadFile(s.settingsFile(name))
	if err != nil {
		return nil
	}
	return splitADIF(string(data))
}

func (s *Service) loadExportState() exportState {
	var st exportState
	if data, err := os.ReadFile(s.settingsFile(exportStateFile)); err == nil {
		_ = json.Unmarshal(data, &st)
	}
	return st
}

// ADIFState returns the numbers for the Log tab.
func (s *Service) ADIFState() ADIFState {
	own := s.readRecords(localLogFile)
	adifFileMu.Lock()
	imp := s.readRecords(importedLogFile)
	es := s.loadExportState()
	adifFileMu.Unlock()
	st := ADIFState{OwnQSOs: len(own), ImportedQSOs: len(imp)}
	if !es.At.IsZero() {
		st.LastExport = es.At.UTC().Format(time.RFC3339)
	}
	if t, err := time.Parse("20060102150405", es.Mark); err == nil {
		st.LastExportTo = t.UTC().Format(time.RFC3339)
	}
	for _, r := range own {
		if qsoEnd(r.fields) > es.Mark {
			st.NewSince++
		}
	}
	return st
}

// ImportADIF asks for an ADIF file and imports its QSOs.
func (s *Service) ImportADIF() (ImportResult, error) {
	s.mu.Lock()
	d := s.dialogs
	s.mu.Unlock()
	if d == nil {
		return ImportResult{}, errNoDialogs
	}
	path, err := d.OpenFile("ADIF")
	if err != nil || path == "" {
		return ImportResult{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ImportResult{}, err
	}
	return s.importADIFData(filepath.Base(path), string(data))
}

// importADIFData adds the new QSOs of an ADIF text to imported.adi.
func (s *Service) importADIFData(name, data string) (ImportResult, error) {
	res := ImportResult{File: name}
	recs := splitADIF(data)
	res.Records = len(recs)
	if len(recs) == 0 {
		return res, fmt.Errorf("%s: no ADIF QSO records found", name)
	}
	adifFileMu.Lock()
	defer adifFileMu.Unlock()
	seen := map[string]bool{}
	for _, r := range s.readRecords(importedLogFile) {
		seen[qsoKey(r.fields)] = true
	}
	for _, r := range s.readRecords(localLogFile) {
		seen[qsoKey(r.fields)] = true
	}
	var sb strings.Builder
	var added []logQSO
	for _, r := range recs {
		k := qsoKey(r.fields)
		if seen[k] {
			res.Duplicates++
			continue
		}
		seen[k] = true
		sb.WriteString(r.raw + "\n")
		added = append(added, logQSOFromADIF(r.fields))
	}
	res.Added = len(added)
	if res.Added == 0 {
		return res, nil
	}
	path := s.settingsFile(importedLogFile)
	_, statErr := os.Stat(path)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return res, err
	}
	if os.IsNotExist(statErr) {
		sb2 := "OctoDeck imported QSOs\n" + adifHeader
		if _, err := f.WriteString(sb2); err != nil {
			f.Close()
			return res, err
		}
	}
	_, err = f.WriteString(sb.String())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return res, err
	}
	s.workedMu.Lock()
	s.wd.imported = append(s.wd.imported, added...)
	s.workedMu.Unlock()
	s.rebuildWorked()
	return res, nil
}

// selectExport returns the records to export and the new last-export mark
// ("" = keep the mark).
func (s *Service) selectExport(req ExportRequest) ([]adifRecord, string, error) {
	from, to := strings.ReplaceAll(req.From, "-", ""), strings.ReplaceAll(req.To, "-", "")
	for _, d := range []string{from, to} {
		if d != "" {
			if _, err := time.Parse("20060102", d); err != nil {
				return nil, "", fmt.Errorf("invalid date %q (YYYY-MM-DD)", d)
			}
		}
	}
	if from != "" && to != "" && from > to {
		return nil, "", errors.New("the start date is after the end date")
	}
	recs := s.readRecords(localLogFile)
	if req.IncludeImported {
		adifFileMu.Lock()
		recs = append(s.readRecords(importedLogFile), recs...)
		adifFileMu.Unlock()
	}
	adifFileMu.Lock()
	es := s.loadExportState()
	adifFileMu.Unlock()
	var out []adifRecord
	mark := ""
	for _, r := range recs {
		d := r.fields["qso_date"]
		end := qsoEnd(r.fields)
		switch {
		case req.SinceLast && end <= es.Mark:
			continue
		case !req.SinceLast && from != "" && d < from:
			continue
		case !req.SinceLast && to != "" && d > to:
			continue
		}
		out = append(out, r)
		if end > mark {
			mark = end
		}
	}
	// Only "all" and "since the last export" move the mark.
	if !req.SinceLast && (from != "" || to != "") {
		mark = ""
	}
	if mark != "" && mark < es.Mark {
		mark = ""
	}
	return out, mark, nil
}

// buildExport renders the export file.
func buildExport(recs []adifRecord, now time.Time) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "OctoDeck ADIF export %s, %d QSOs\n", now.UTC().Format("2006-01-02 15:04Z"), len(recs))
	ts := now.UTC().Format("20060102 150405")
	fmt.Fprintf(&sb, "<adif_ver:5>3.1.4 <programid:8>OctoDeck <created_timestamp:%d>%s <eoh>\n", len(ts), ts)
	for _, r := range recs {
		sb.WriteString(r.raw + "\n")
	}
	return sb.String()
}

// ExportADIF asks for a file name and writes the selected QSOs as ADIF.
func (s *Service) ExportADIF(req ExportRequest) (ExportResult, error) {
	recs, mark, err := s.selectExport(req)
	if err != nil {
		return ExportResult{}, err
	}
	if len(recs) == 0 {
		return ExportResult{}, errors.New("no QSOs to export")
	}
	s.mu.Lock()
	d := s.dialogs
	s.mu.Unlock()
	if d == nil {
		return ExportResult{}, errNoDialogs
	}
	now := s.clock()
	path, err := d.SaveFile("ADIF", "octodeck-"+now.UTC().Format("20060102-1504")+".adi")
	if err != nil || path == "" {
		return ExportResult{}, err
	}
	return s.writeExport(path, recs, mark, now)
}

func (s *Service) writeExport(path string, recs []adifRecord, mark string, now time.Time) (ExportResult, error) {
	if err := os.WriteFile(path, []byte(buildExport(recs, now)), 0o644); err != nil {
		return ExportResult{}, err
	}
	if mark != "" {
		adifFileMu.Lock()
		data, _ := json.Marshal(exportState{At: now, Mark: mark})
		err := os.WriteFile(s.settingsFile(exportStateFile), data, 0o600)
		adifFileMu.Unlock()
		if err != nil {
			return ExportResult{}, err
		}
	}
	return ExportResult{File: path, QSOs: len(recs)}, nil
}
