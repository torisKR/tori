//go:build !js

package app

import "embed"

// The app's big files, built in. On the web they are files beside the page,
// or left out with what needs them (bigfiles_js.go).

var (
	twemojiBin []byte

	cjdictBin []byte

	beautifulMermaidGz []byte

	testZhWav []byte

	gwcAssets embed.FS

	apAssets embed.FS

	gwlFS embed.FS
)

// polTwArchive is Twemoji's SVGs (pol_twemoji.go).
func polTwArchive() []byte { return twemojiBin }

// z6wCJDictGz is the dictionary words of Chinese and Japanese end by
// (z6w_words.go).
func z6wCJDictGz() []byte { return cjdictBin }

// m2BmBundle is the renderer of Mermaid diagrams (m2_bm.go).
func m2BmBundle() []byte { return beautifulMermaidGz }

// speechTestClip is the clip Test Recognition transcribes: a few seconds of
// Mandarin (speech_assets/NOTICE), 16 kHz mono WAV, as a dictation is sent.
func speechTestClip() []byte { return testZhWav }
