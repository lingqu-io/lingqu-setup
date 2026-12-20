//go:build !fakegateway

package gateway

// Lingqu's addresses. They are constants on purpose: this tool sets up Lingqu
// and nothing else.
const (
	API  = "https://api.lingqu.io"
	Site = "https://lingqu.io"
)
