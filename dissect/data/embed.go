package data

import _ "embed"

// Items is the item catalog shipped with the parser.
//
//go:embed items.tsv
var Items []byte
