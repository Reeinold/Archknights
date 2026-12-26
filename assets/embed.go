package assets

import _ "embed"

//go:embed icon.png
var IconPNG []byte

//go:embed client_icon.png
var ClientIconPNG []byte

//go:embed netguard.so
var NetGuardSO []byte
