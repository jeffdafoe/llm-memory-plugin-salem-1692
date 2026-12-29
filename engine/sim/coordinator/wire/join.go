package wire

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// join.go — a village asks to join (LLM-1638). There is no message of its own for that: a
// request is a login that waits. The village makes a key and logs in with it. The coordinator
// does not know the key, and answers with Waiting and a code. The village tries again until
// whoever runs the coordinator has approved it, and then the same login succeeds.

// HeaderAddress is where the players of the village play, like https://village.example.com. A
// village sends it with each login. It also says: "if you do not know this key, take it as a
// request to join". An engine from before LLM-1638 does not send it, and reads WrongKey.
const HeaderAddress = "X-Village-Address"

// Why a login that is a request does not get a connection. Only a village that sent
// HeaderAddress gets one of these.
const (
	Waiting        = "waiting"         // for the owner of the coordinator. The Refusal has the Code
	Checking       = "checking"        // the coordinator is looking whether the village is at its address
	Unreachable    = "unreachable"     // nobody answers there. Also a sanity check of a connected village
	AnotherVillage = "another_village" // somebody answers there, but not this village
	Declined       = "declined"        // the owner said no
	Revoked        = "revoked"         // the owner has ended this key
	Full           = "full"            // too many requests wait already
)

// AddressCheckPath is what the coordinator asks for at the address of a village, with
// ?nonce= behind it. The answer is an AddressCheck.
const AddressCheckPath = "/api/village/coordinator/check"

// AddressCheck shows that the engine with this key is at this address.
type AddressCheck struct {
	Proof string `json:"proof"`
}

// Proof is what only an engine with the key can answer to a nonce. The coordinator has the
// hash of the key and not the key, so the proof is made from the hash.
//
// host is the host name of the coordinator, each side as it knows it itself. A village gives its
// key to its coordinator with each login. Without the name that one could log in with it at
// another coordinator, as this village, and the village would prove there that it is true.
func Proof(keyHash []byte, host, nonce string) string {
	mac := hmac.New(sha256.New, keyHash)
	fmt.Fprintf(mac, "address %d:%s %s", len(host), host, nonce)
	return hex.EncodeToString(mac.Sum(nil))
}
