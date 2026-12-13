// Package data holds files shipped with OctoDeck.
package data

import _ "embed"

// DXpeditions is the shared DXpedition list (dxpeditions.json), embedded as
// a fallback for the downloaded copy.
//
//go:embed dxpeditions.json
var DXpeditions []byte
