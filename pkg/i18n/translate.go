// Package i18n renders SKM messages using the language selected at startup.
package i18n

import (
	"errors"
	"fmt"
	"strings"

	"github.com/alswl/skm/skm/pkg/common"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/message/catalog"
)

// Translator is a process or UI language snapshot. Its zero value uses English.
type Translator struct {
	printer *message.Printer
}

// Startup resolves the persistent preference and POSIX locale variables.
func Startup(preference string, getenv func(string) string) Translator {
	switch strings.TrimSpace(preference) {
	case "en":
		return Translator{}
	case "zh-CN":
		return Translator{printer: chinesePrinter}
	}
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		value := strings.TrimSpace(getenv(name))
		if value == "" {
			continue
		}
		value, _, _ = strings.Cut(value, ".")
		value, _, _ = strings.Cut(value, "@")
		tag, err := language.Parse(strings.ReplaceAll(value, "_", "-"))
		if err != nil {
			return Translator{}
		}
		base, _ := tag.Base()
		_, script, region := tag.Raw()
		if base.String() == "zh" && (script.String() == "Hans" ||
			(script.String() == "Zzzz" && (region.String() == "CN" || region.String() == "SG"))) {
			return Translator{printer: chinesePrinter}
		}
		return Translator{}
	}
	return Translator{}
}

// Chinese reports whether this snapshot uses the Simplified Chinese catalog.
func (t Translator) Chinese() bool { return t.printer != nil }

// Text translates an English source message.
func (t Translator) Text(source string) string {
	if t.printer == nil || textMessages[source] == "" {
		return source
	}
	return t.printer.Sprintf(message.Key(source, source))
}

// Format renders a source format string and preserves fmt semantics.
func (t Translator) Format(source string, args ...any) string {
	return fmt.Sprintf(t.Text(source), args...)
}

// Error translates a diagnostic at the human output boundary.
func (t Translator) Error(err error) string {
	if err == nil {
		return ""
	}
	if !t.Chinese() {
		return err.Error()
	}
	var diagnostic *common.Diagnostic
	if errors.As(err, &diagnostic) && err.Error() == diagnostic.Error() {
		key, args := diagnostic.Message()
		if diagnosticMessages[key] != "" {
			translation := t.printer.Sprintf(message.Key("diagnostic."+key, err.Error()))
			for i, arg := range args {
				switch value := arg.(type) {
				case error:
					args[i] = t.Error(value)
				case common.EntryKind:
					args[i] = t.Text(string(value))
				case common.Status:
					args[i] = t.Text(string(value))
				}
			}
			return fmt.Sprintf(translation, args...)
		}
	}
	return t.Text(err.Error())
}

// ErrorText renders a compatible report's diagnostic when present.
func (t Translator) ErrorText(text string, err error) string {
	if err == nil {
		return t.Text(text)
	}
	return t.Error(err)
}

func makeChinesePrinter() *message.Printer {
	b := catalog.NewBuilder(catalog.Fallback(language.English))
	set := func(key, text string) {
		// Preserve fmt verbs and shell substitutions literally. The latter
		// otherwise look like named substitutions to message/catalog.
		literal := strings.NewReplacer("%", "%%", "${", "${literalDollar}{").Replace(text)
		if err := b.Set(language.SimplifiedChinese, key,
			catalog.Var("literalDollar", catalog.String("$")), catalog.String(literal)); err != nil {
			panic(err)
		}
	}
	for key, text := range textMessages {
		set(key, text)
	}
	for key, text := range diagnosticMessages {
		set("diagnostic."+key, text)
	}
	return message.NewPrinter(language.SimplifiedChinese, message.Catalog(b))
}

var chinesePrinter = makeChinesePrinter()
