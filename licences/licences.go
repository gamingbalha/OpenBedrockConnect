// Package licences holds the licences of the libraries inside the published
// programs. Its test writes and checks licences.txt.
package licences

import _ "embed"

//go:embed licences.txt
var Text string
