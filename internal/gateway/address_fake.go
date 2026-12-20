//go:build fakegateway

package gateway

// Addresses of a stand-in on this computer, for trying the wizard by hand with
// -tags fakegateway. Release builds never set this tag.
const (
	API  = "http://127.0.0.1:18990"
	Site = "http://127.0.0.1:18990"
)
