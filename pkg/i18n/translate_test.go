package i18n

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/alswl/skm/skm/pkg/common"
)

func TestStartupLanguage(t *testing.T) {
	for _, tc := range []struct {
		name, preference, all, messages, lang string
		chinese                               bool
	}{
		{name: "system Chinese", lang: "zh_CN.UTF-8", chinese: true},
		{name: "system Simplified script", lang: "zh-Hans", chinese: true},
		{name: "Singapore", lang: "zh_SG.UTF-8", chinese: true},
		{name: "Traditional script", lang: "zh-Hant-CN"},
		{name: "unsupported", lang: "fr_FR.UTF-8"},
		{name: "LC_MESSAGES", messages: "en_GB.UTF-8", lang: "zh_CN.UTF-8"},
		{name: "LC_ALL", all: "C", messages: "zh_CN.UTF-8"},
		{name: "Chinese override", preference: "zh-CN", all: "C", chinese: true},
		{name: "English override", preference: "en", all: "zh_CN.UTF-8"},
		{name: "unknown override", preference: "other", all: "zh_CN.UTF-8", chinese: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := map[string]string{"LC_ALL": tc.all, "LC_MESSAGES": tc.messages, "LANG": tc.lang}
			got := Startup(tc.preference, func(key string) string { return env[key] })
			if got.Chinese() != tc.chinese {
				t.Fatalf("Chinese() = %v, want %v", got.Chinese(), tc.chinese)
			}
			env["LC_ALL"] = "en_US.UTF-8"
			if got.Chinese() != tc.chinese {
				t.Fatal("language changed during the session")
			}
		})
	}
}

func TestCatalogEntries(t *testing.T) {
	zh := Startup("zh-CN", func(string) string { return "" })
	for source, target := range textMessages {
		if strings.TrimSpace(source) == "" || strings.TrimSpace(target) == "" || zh.Text(source) != target {
			t.Errorf("invalid translation for %q: %q", source, zh.Text(source))
		}
	}
	for key, target := range diagnosticMessages {
		if strings.TrimSpace(key) == "" || strings.TrimSpace(target) == "" {
			t.Errorf("invalid diagnostic key %q", key)
		}
	}
	if got := zh.Format("imported %s (%s) via %s", "review", "技能", "local"); got != "已通过 local 导入 review（技能）" {
		t.Fatalf("indexed formatting produced %q", got)
	}
	if got := zh.Text("fixture missing translation"); got != "fixture missing translation" {
		t.Fatalf("missing message = %q", got)
	}
	err := common.Diagnosticf("update.resolve", "update: %w", errors.New("opaque cause"))
	if got := zh.Error(common.WithExitCode(err, common.ExitObject)); got != "更新：opaque cause" {
		t.Fatalf("translated error = %q", got)
	}
}

// Check every catalog format so changes such as swapping the name and the
// count, dropping a path, or rendering an error with the wrong verb fail CI.
func TestCatalogFormatArguments(t *testing.T) {
	for source, translated := range textMessages {
		if !reflect.DeepEqual(formatArguments(source), formatArguments(translated)) {
			t.Errorf("format arguments differ for %q -> %q", source, translated)
		}
	}
	seen := make(map[string]bool)
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch fn := call.Fun.(type) {
			case *ast.SelectorExpr:
				owner, ok := fn.X.(*ast.Ident)
				if !ok || owner.Name != "common" || fn.Sel.Name != "Diagnosticf" {
					return true
				}
			case *ast.Ident:
				if file.Name.Name != "providers" || fn.Name != "diagnosticf" {
					return true
				}
			default:
				return true
			}
			key, keyOK := stringLiteral(call.Args[0])
			format, formatOK := stringLiteral(call.Args[1])
			if !keyOK || !formatOK {
				t.Errorf("%s: use literal diagnostic key and format", path)
				return true
			}
			seen[key] = true
			translated, ok := diagnosticMessages[key]
			if !ok {
				t.Errorf("%s: missing translation for %q", path, key)
				return true
			}
			if !reflect.DeepEqual(formatArguments(format), formatArguments(translated)) {
				t.Errorf("%s: format arguments differ for diagnostic %q", path, key)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for key := range diagnosticMessages {
		if !seen[key] {
			t.Errorf("unused diagnostic translation %q", key)
		}
	}
}

var formatVerb = regexp.MustCompile(`%%|%(?:\[([0-9]+)\])?[-+# 0]*[0-9]*(?:\.[0-9]+)?([a-zA-Z])`)

func formatArguments(format string) map[int]string {
	result := make(map[int]string)
	next := 1
	for _, match := range formatVerb.FindAllStringSubmatch(format, -1) {
		if match[0] == "%%" {
			continue
		}
		if match[1] != "" {
			next, _ = strconv.Atoi(match[1])
		}
		verb := match[2]
		if verb == "w" {
			// The error remains wrapped in common.Diagnostic. Its human
			// rendering is passed to the translated message as a string.
			verb = "s"
		}
		result[next] += verb
		next++
	}
	return result
}

func stringLiteral(node ast.Expr) (string, bool) {
	literal, ok := node.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", false
	}
	result, err := strconv.Unquote(literal.Value)
	return result, err == nil
}
