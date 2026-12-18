//go:build !windows

package winutil

// KeyChord is a copy or paste shortcut pressed anywhere on the desktop.
type KeyChord uint8

const (
	ChordCopy KeyChord = iota + 1
	ChordPaste
	ChordUndo
	ChordSave
)

// WatchKeyChords is a no-op off Windows.
func WatchKeyChords(onCopy, onPaste, onUndo, onSave func()) func() { return func() {} }
