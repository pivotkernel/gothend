package router

import "fmt"

const (
	TagAdminHandler = `group:"admin-handler"`
	TagModule       = `group:"modules"`
)

// HandlerTag is the Fx group for the handlers of one API module, e.g.
// HandlerTag("v1") == `group:"v1-handler"`. Each API gets its own group so its
// handlers never leak into another API's mount point.
func HandlerTag(api string) string {
	return fmt.Sprintf(`group:"%s-handler"`, api)
}
