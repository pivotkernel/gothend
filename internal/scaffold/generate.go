package scaffold

import (
	"bytes"
	"embed"
	"fmt"
	"go/format"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"text/template"
)

//go:embed templates/*.tmpl all:templates/new
var templates embed.FS

func validName(name string) bool {
	return regexp.MustCompile(`^[a-z][a-z0-9]*$`).MatchString(name) && !token.Lookup(name).IsKeyword() && name != "init" && name != "main"
}

func generate(root, kind, name, transport, module string) (plan, string, error) {
	if !validName(name) {
		return nil, "", fmt.Errorf("invalid name %q: use lowercase letters and digits, starting with a letter; Go keywords are reserved", name)
	}
	path, err := modulePath(root)
	if err != nil {
		return nil, "", err
	}
	data := NewCodeGenParams(module, name)
	data.Import = path
	p := plan{}
	render := func(source, destination string) error {
		tmpl, err := template.New(source).Option("missingkey=error").ParseFS(templates, "templates/"+source)
		if err != nil {
			return err
		}
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, data); err != nil {
			return err
		}
		result := buf.Bytes()
		if strings.HasSuffix(destination, ".go") {
			result, err = format.Source(result)
			if err != nil {
				return err
			}
		}
		return p.put(root, destination, result, true)
	}
	var next string
	if kind == "add module" {
		err = render("module.go.tmpl", "app/modules/"+name+"/module.go")
		if err == nil {
			err = render("service.go.tmpl", "app/modules/"+name+"/service.go")
		}
		if err == nil {
			err = inject(root, p, "app/module.go", map[string]string{
				"// #inject:moduleImport": name + "module " + strconv.Quote(path+"/app/modules/"+name),
				"// #inject:module":       name + "module.Module(),",
			})
		}
		next = "Application module registered in app/module.go."
	} else {
		switch transport {
		case "http":
			if !validName(module) {
				return nil, "", fmt.Errorf("invalid HTTP module %q", module)
			}
			err = render("http.go.tmpl", "api/"+module+"/"+name+"/handler.go")
			if err == nil {
				err = wireHTTP(root, p, path, module, name)
			}
			next = fmt.Sprintf("HTTP handler registered in api/%s/module.go. Enable that API module to serve /%s beneath its base path.", module, name)
		case "grpc":
			err = render("grpc.proto.tmpl", "proto/"+name+"/v1/"+name+".proto")
			next = fmt.Sprintf("Run just proto, then implement api/grpc/%s using the generated %sServiceServer interface and register it with grpcserver.ProvideHandler in api/grpc/module.go. The service must include gothend.GRPC().", name, data.Type)
		case "graphql":
			err = render("graphql.graphqls.tmpl", "api/graphql/graph/"+name+".graphqls")
			next = "Run just graphql, implement the generated resolver, and include gothend.GraphQL() with a provided graphql.ExecutableSchema."
		case "ws":
			err = render("ws.go.tmpl", "api/ws/"+name+"/handler.go")
			if err == nil {
				err = inject(root, p, "api/ws/module.go", map[string]string{
					"// #inject:moduleImport": name + "ws " + strconv.Quote(path+"/api/ws/"+name),
					"// #inject:module":       "wsserver.ProvideHandler(" + name + "ws.NewHandler),",
				})
			}
			next = fmt.Sprintf("WebSocket handler registered in api/ws/module.go: send {\"type\":\"%s.get\"}. The service must include gothend.WebSocket().", name)
		default:
			return nil, "", fmt.Errorf("unsupported transport %q: choose http, grpc, graphql, or ws", transport)
		}
	}
	if err != nil {
		return nil, "", err
	}
	return p, next, nil
}

// wireHTTP uses explicit slots shared by all HTTP API modules, which are
// declared with router.APIModule(module, ...).
func wireHTTP(root string, p plan, modulePath, module, name string) error {
	return inject(root, p, "api/"+module+"/module.go", map[string]string{
		"// #inject:moduleImport": name + "api " + strconv.Quote(modulePath+"/api/"+module+"/"+name),
		"// #inject:module":       "router.ProvideFor(" + strconv.Quote(module) + ", " + name + "api.NewHandler),",
	})
}
