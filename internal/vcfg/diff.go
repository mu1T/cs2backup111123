package vcfg

import (
	"path/filepath"
	"sort"
	"strings"

	"cs2backup/internal/logger"
)

func formatVCFGNote(fileLabel, extra string) string {
	switch {
	case fileLabel != "" && extra != "":
		return fileLabel + " · " + extra
	case fileLabel != "":
		return fileLabel
	default:
		return extra
	}
}

func diffBindingMap(kind, prefix string, oldMap, newMap map[string]string, fileLabel string) []logger.LogChange {
	keySet := make(map[string]struct{}, len(oldMap)+len(newMap))
	for k := range oldMap {
		keySet[k] = struct{}{}
	}
	for k := range newMap {
		keySet[k] = struct{}{}
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	changes := make([]logger.LogChange, 0)
	for _, k := range keys {
		oldVal, hasOld := oldMap[k]
		newVal, hasNew := newMap[k]
		displayKey := k
		if prefix != "" {
			displayKey = prefix + k
		}

		switch {
		case hasOld && hasNew:
			if oldVal == newVal {
				continue
			}
			extra := ""
			if newVal == "<unbound>" {
				extra = "按键已解绑"
			}
			changes = append(changes, logger.LogChange{
				Kind:     kind,
				Action:   "replace",
				Key:      displayKey,
				OldValue: oldVal,
				NewValue: newVal,
				Note:     formatVCFGNote(fileLabel, extra),
			})
		case !hasOld && hasNew:
			extra := ""
			if newVal == "<unbound>" {
				extra = "显式解绑默认键位"
			}
			changes = append(changes, logger.LogChange{
				Kind:     kind,
				Action:   "add",
				Key:      displayKey,
				NewValue: newVal,
				Note:     formatVCFGNote(fileLabel, extra),
			})
		case hasOld && !hasNew:
			changes = append(changes, logger.LogChange{
				Kind:     kind,
				Action:   "remove",
				Key:      displayKey,
				OldValue: oldVal,
				Note:     fileLabel,
			})
		}
	}
	return changes
}

// DiffVCFG computes semantic changes across bindings, analogbindings, and convars between two .vcfg blobs.
func DiffVCFG(oldBytes, newBytes []byte, fileLabel string) []logger.LogChange {
	oldParsed := ParseVCFG(oldBytes)
	newParsed := ParseVCFG(newBytes)

	var changes []logger.LogChange
	changes = append(changes, diffBindingMap("bind", "bind ", oldParsed.Bindings, newParsed.Bindings, fileLabel)...)
	changes = append(changes, diffBindingMap("bind", "analog ", oldParsed.AnalogBindings, newParsed.AnalogBindings, fileLabel)...)

	convarKeys := make(map[string]struct{}, len(oldParsed.Convars)+len(newParsed.Convars))
	for k := range oldParsed.Convars {
		convarKeys[k] = struct{}{}
	}
	for k := range newParsed.Convars {
		convarKeys[k] = struct{}{}
	}
	sortedKeys := make([]string, 0, len(convarKeys))
	for k := range convarKeys {
		sortedKeys = append(sortedKeys, k)
	}
	sort.Strings(sortedKeys)

	for _, k := range sortedKeys {
		oldEntry, hasOld := oldParsed.Convars[k]
		newEntry, hasNew := newParsed.Convars[k]
		switch {
		case hasOld && hasNew:
			if oldEntry.Value == newEntry.Value {
				continue
			}
			extra := ""
			if newEntry.RawKey != k {
				extra = "磁盘键 " + newEntry.RawKey
			}
			changes = append(changes, logger.LogChange{
				Kind:     "convar",
				Action:   "replace",
				Key:      k,
				OldValue: oldEntry.Value,
				NewValue: newEntry.Value,
				Note:     formatVCFGNote(fileLabel, extra),
			})
		case !hasOld && hasNew:
			extra := ""
			if newEntry.RawKey != k {
				extra = "磁盘键 " + newEntry.RawKey
			}
			changes = append(changes, logger.LogChange{
				Kind:     "convar",
				Action:   "add",
				Key:      k,
				NewValue: newEntry.Value,
				Note:     formatVCFGNote(fileLabel, extra),
			})
		case hasOld && !hasNew:
			extra := ""
			if oldEntry.RawKey != k {
				extra = "磁盘键 " + oldEntry.RawKey
			}
			changes = append(changes, logger.LogChange{
				Kind:     "convar",
				Action:   "remove",
				Key:      k,
				OldValue: oldEntry.Value,
				Note:     formatVCFGNote(fileLabel, extra),
			})
		}
	}

	return changes
}

type parsedCFG struct {
	binds   map[string]string
	aliases map[string]string
	convars map[string]string
	execs   map[string]bool
}

func parseCFG(data []byte) parsedCFG {
	out := parsedCFG{
		binds:   make(map[string]string),
		aliases: make(map[string]string),
		convars: make(map[string]string),
		execs:   make(map[string]bool),
	}
	stmts, _ := ParseCFGStatements(data, "")
	for _, stmt := range stmts {
		switch stmt.Kind {
		case StmtBind:
			out.binds[stmt.Args[0]] = strings.Join(stmt.Args[1:], " ")
		case StmtBindToggle:
			out.binds[stmt.Args[0]] = "toggle " + strings.Join(stmt.Args[1:], " ")
		case StmtUnbind:
			out.binds[stmt.Args[0]] = "<unbound>"
		case StmtUnbindAll:
			out.execs["unbindall"] = true
		case StmtAlias:
			body := ""
			if len(stmt.Args) >= 2 {
				body = strings.Join(stmt.Args[1:], " ")
			}
			out.aliases[stmt.Args[0]] = body
		case StmtExec:
			out.execs[stmt.Command+" "+strings.Join(stmt.Args, " ")] = true
		case StmtConvar:
			out.convars[stmt.Command] = strings.Join(stmt.Args, " ")
		default:
			out.execs[stmt.Raw] = true
		}
	}
	return out
}

// DiffCFGText computes semantic command, bind, alias, and convar changes between two .cfg texts.
func DiffCFGText(oldBytes, newBytes []byte, fileLabel string) []logger.LogChange {
	oldParsed := parseCFG(oldBytes)
	newParsed := parseCFG(newBytes)

	var changes []logger.LogChange
	changes = append(changes, diffBindingMap("bind", "bind ", oldParsed.binds, newParsed.binds, fileLabel)...)
	changes = append(changes, diffBindingMap("convar", "alias ", oldParsed.aliases, newParsed.aliases, fileLabel)...)
	changes = append(changes, diffBindingMap("convar", "", oldParsed.convars, newParsed.convars, fileLabel)...)

	// Standalone commands (exec, unbindall, etc.)
	execSet := make(map[string]struct{}, len(oldParsed.execs)+len(newParsed.execs))
	for k := range oldParsed.execs {
		execSet[k] = struct{}{}
	}
	for k := range newParsed.execs {
		execSet[k] = struct{}{}
	}
	execKeys := make([]string, 0, len(execSet))
	for k := range execSet {
		execKeys = append(execKeys, k)
	}
	sort.Strings(execKeys)
	for _, k := range execKeys {
		inOld := oldParsed.execs[k]
		inNew := newParsed.execs[k]
		if !inOld && inNew {
			changes = append(changes, logger.LogChange{
				Kind:     "line",
				Action:   "add",
				Key:      k,
				NewValue: "启用",
				Note:     fileLabel,
			})
		} else if inOld && !inNew {
			changes = append(changes, logger.LogChange{
				Kind:     "line",
				Action:   "remove",
				Key:      k,
				OldValue: "启用",
				Note:     fileLabel,
			})
		}
	}

	return changes
}

// IsSupportedSemanticFile reports whether relPath can be parsed into command/key-value diffs.
func IsSupportedSemanticFile(relPath string) bool {
	lower := strings.ToLower(filepath.Base(relPath))
	if strings.HasSuffix(lower, "_lastclouded") {
		return false
	}
	return strings.HasSuffix(lower, ".vcfg") || strings.HasSuffix(lower, ".cfg")
}
