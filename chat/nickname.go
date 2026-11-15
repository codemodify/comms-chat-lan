package chat

import "math/rand/v2"

// A new identity's nickname: an adjective and an animal or a thing,
// "wobbly-otter", picked once when identity.json is made and kept there
// (the owner, 2026-11-14). The person changes it in Settings; clientd's
// --nick (COMMS_CHAT_LAN_NICK) overrides it for one run without writing
// it. An identity made before this keeps the nickname it has.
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
