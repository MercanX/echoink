//go:build setup_payload

package main

import _ "embed"

// payload packaging/build-setup.ps1'in ürettiği kurulum paketidir. Dosya depoya
// girmez; olağan derleme ve testler bu etiketi kullanmaz.
//
//go:embed payload.zip
var payload []byte
