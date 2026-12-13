package ftx

// benchBaselinePct is the minimum share of WSJT-X decodes the decoder must
// find in testdata/bench (regression guard; raise it when the decoder improves).
const benchBaselinePct = 83.0 // measured 85.3 % (DefaultParams, Dec 2026)
