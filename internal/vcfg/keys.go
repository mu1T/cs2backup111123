package vcfg

// canonicalKeyAliases maps Source 2 / CS2 USB HID physical scancodes and legacy keypad
// aliases to canonical logical key names so conflict checks, re-bind loops, and managed
// keybind edits recognize `scancode26` == `w` or `scancode225` == `shift` without mutating
// the user's raw key token.
var canonicalKeyAliases = map[string]string{
	// Letters A-Z (USB HID 4..29)
	"scancode4":  "a",
	"scancode5":  "b",
	"scancode6":  "c",
	"scancode7":  "d",
	"scancode8":  "e",
	"scancode9":  "f",
	"scancode10": "g",
	"scancode11": "h",
	"scancode12": "i",
	"scancode13": "j",
	"scancode14": "k",
	"scancode15": "l",
	"scancode16": "m",
	"scancode17": "n",
	"scancode18": "o",
	"scancode19": "p",
	"scancode20": "q",
	"scancode21": "r",
	"scancode22": "s",
	"scancode23": "t",
	"scancode24": "u",
	"scancode25": "v",
	"scancode26": "w",
	"scancode27": "x",
	"scancode28": "y",
	"scancode29": "z",

	// Number row 1..0 (USB HID 30..39)
	"scancode30": "1",
	"scancode31": "2",
	"scancode32": "3",
	"scancode33": "4",
	"scancode34": "5",
	"scancode35": "6",
	"scancode36": "7",
	"scancode37": "8",
	"scancode38": "9",
	"scancode39": "0",

	// Controls & punctuation (USB HID 40..57)
	"scancode40": "enter",
	"scancode41": "escape",
	"scancode42": "backspace",
	"scancode43": "tab",
	"scancode44": "space",
	"scancode45": "-",
	"minus":      "-",
	"scancode46": "=",
	"equals":     "=",
	"scancode47": "[",
	"lbracket":   "[",
	"scancode48": "]",
	"rbracket":   "]",
	"scancode49": `\`,
	"backslash":  `\`,
	"scancode51": "semicolon",
	";":          "semicolon",
	"scancode52": "'",
	"apostrophe": "'",
	"scancode53": "`",
	"backquote":  "`",
	"~":          "`",
	"scancode54": ",",
	"comma":      ",",
	"scancode55": ".",
	"period":     ".",
	"scancode56": "/",
	"slash":      "/",
	"scancode57": "capslock",

	// Function keys F1..F12 (USB HID 58..69)
	"scancode58": "f1",
	"scancode59": "f2",
	"scancode60": "f3",
	"scancode61": "f4",
	"scancode62": "f5",
	"scancode63": "f6",
	"scancode64": "f7",
	"scancode65": "f8",
	"scancode66": "f9",
	"scancode67": "f10",
	"scancode68": "f11",
	"scancode69": "f12",

	// Navigation & arrows (USB HID 70..82)
	"scancode70": "printscreen",
	"scancode71": "scrolllock",
	"scancode72": "pause",
	"scancode73": "ins",
	"scancode74": "home",
	"scancode75": "pgup",
	"scancode76": "del",
	"scancode77": "end",
	"scancode78": "pgdn",
	"scancode79": "rightarrow",
	"scancode80": "leftarrow",
	"scancode81": "downarrow",
	"scancode82": "uparrow",

	// Keypad (USB HID 83..99 & CS:GO legacy kp_* names)
	"scancode83":     "kp_numlock",
	"scancode84":     "kp_divide",
	"kp_slash":       "kp_divide",
	"scancode85":     "kp_multiply",
	"scancode86":     "kp_minus",
	"scancode87":     "kp_plus",
	"scancode88":     "kp_enter",
	"scancode89":     "kp_1",
	"kp_end":         "kp_1",
	"scancode90":     "kp_2",
	"kp_downarrow":   "kp_2",
	"scancode91":     "kp_3",
	"kp_pgdn":        "kp_3",
	"scancode92":     "kp_4",
	"kp_leftarrow":   "kp_4",
	"scancode93":     "kp_5",
	"scancode94":     "kp_6",
	"kp_rightarrow":  "kp_6",
	"scancode95":     "kp_7",
	"kp_home":        "kp_7",
	"scancode96":     "kp_8",
	"kp_uparrow":     "kp_8",
	"scancode97":     "kp_9",
	"kp_pgup":        "kp_9",
	"scancode98":     "kp_0",
	"kp_ins":         "kp_0",
	"scancode99":     "kp_del",

	// Modifiers (USB HID 224..231)
	"scancode224": "ctrl",
	"scancode225": "shift",
	"scancode226": "alt",
	"scancode227": "lwin",
	"scancode228": "rctrl",
	"scancode229": "rshift",
	"scancode230": "ralt",
	"scancode231": "rwin",
}

// CanonicalBindKey maps a raw CS2 key token (including USB HID `scancode*` and legacy
// keypad/punctuation aliases) to a canonical lower-case key identity for semantic comparison.
func CanonicalBindKey(rawKey string) string {
	norm := NormalizeBindKey(rawKey)
	if norm == "" {
		return ""
	}
	if mapped, ok := canonicalKeyAliases[norm]; ok {
		return mapped
	}
	return norm
}

// BindKeysEquivalent reports whether two CS2 key tokens refer to the same physical/logical key
// (for example, `scancode26` and `W`, or `scancode225` and `shift`).
func BindKeysEquivalent(a, b string) bool {
	ca := CanonicalBindKey(a)
	cb := CanonicalBindKey(b)
	return ca != "" && ca == cb
}
