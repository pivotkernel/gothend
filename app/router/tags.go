package router

const (
	TagAdminHandler = `group:"admin-handler"`
	TagModule       = `group:"modules"`

	// Version-scoped handler tags.
	// Each API version gets its own tag so its Registrars never mix with
	// another version's router.  Add TagV2Handler when v2 is introduced.
	TagV1Handler = `group:"v1-handler"`
)
