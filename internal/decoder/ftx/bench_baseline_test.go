package ftx

// benchBaselinePct is the minimum share of WSJT-X decodes the decoder must
// find in testdata/bench (regression guard; raise it when the decoder improves).
const benchBaselinePct = 88.0 // measured 91.0 % (DefaultParams, hashed calls matched, Dec 2026)
