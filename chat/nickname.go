package chat

import (
	"math/rand/v2"
	"os"
	"strings"

	userx "goframework.io/xtend-user"
)

// A new identity's nickname: an adjective and an animal or a thing,
// "wobbly-otter", picked once when identity.json is made and kept there
// (the owner, 2026-11-14). The person changes it in Settings; clientd's
// --nick (COMMS_CHAT_LAN_NICK) overrides it for one run without writing
// it. An identity made before this keeps a nickname the person chose; the
// one the old code made by itself, "<login>@<host>", is replaced by a
// random one at the next start (isOldDefaultNick).
//
// The words are ours, light-hearted on purpose and checked by a test:
// lower case ASCII letters only, no word twice, so every name is
// "word-word" and reads aloud.

// nickAdjectives are the first half of a random nickname.
var nickAdjectives = []string{
	"bouncy", "brave", "breezy", "bubbly", "chirpy", "clever", "cosmic", "cozy",
	"crispy", "curious", "dapper", "dizzy", "dreamy", "fluffy", "frosty", "fuzzy",
	"gentle", "giggly", "glossy", "groovy", "grumpy", "happy", "humble", "jazzy",
	"jolly", "jumpy", "lucky", "mellow", "merry", "mighty", "misty", "nimble",
	"noble", "peppy", "perky", "plucky", "polite", "quirky", "rumbly", "rusty",
	"shiny", "silly", "sleepy", "snappy", "snazzy", "soggy", "sparkly", "speedy",
	"spiffy", "squeaky", "steady", "sturdy", "sunny", "swift", "tidy", "tiny",
	"toasty", "twirly", "velvet", "wiggly", "wise", "witty", "wobbly", "zippy",
}

// nickNouns are the second half: animals, and things found in a kitchen,
// a band or a pocket.
var nickNouns = []string{
	"acorn", "alpaca", "badger", "banjo", "beaver", "biscuit", "bison", "capybara",
	"comet", "compass", "crayon", "crumpet", "dumpling", "flamingo", "gecko", "gopher",
	"hamster", "hedgehog", "heron", "kazoo", "kettle", "kitten", "koala", "lantern",
	"lemur", "llama", "marble", "marmot", "meerkat", "mitten", "moose", "muffin",
	"narwhal", "newt", "noodle", "octopus", "otter", "owl", "pancake", "panda",
	"parrot", "pebble", "pelican", "penguin", "pinecone", "platypus", "pretzel", "puffin",
	"pumpkin", "raccoon", "radish", "rocket", "teacup", "teapot", "toucan", "trombone",
	"tuba", "turnip", "turtle", "ukulele", "waffle", "walnut", "walrus", "wombat",
}

// RandomNick is a nickname for a new identity: "wobbly-otter", one of
// 64 x 64.
func RandomNick() string {
	return nickAdjectives[rand.IntN(len(nickAdjectives))] + "-" + nickNouns[rand.IntN(len(nickNouns))]
}

// isOldDefaultNick reports whether nick is the one the code before
// 2026-11-14 made by itself for a new identity on this machine and user:
// the login name (Windows' DOMAIN\name without its domain), "@", the host
// name without ".local"; or "someone" where there was no login name. It
// is computed again now and compared exactly, so a nickname the person
// typed is kept, unless they typed exactly that; and an identity made
// under another login or host name (a renamed machine, a copied folder)
// keeps it too.
func isOldDefaultNick(nick string) bool {
	nick = strings.TrimSpace(nick)
	if nick == "someone" {
		return true
	}
	u, err := userx.Current()
	if err != nil {
		return false
	}
	login := strings.TrimSpace(u.Name[strings.LastIndex(u.Name, "\\")+1:])
	host, err := os.Hostname()
	if login == "" || err != nil || host == "" {
		return false
	}
	return nick == login+"@"+strings.TrimSuffix(host, ".local")
}
