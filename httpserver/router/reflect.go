package router

import (
	"fmt"
	"reflect"
	"strings"
)

// Reflect calls reflectController on each AppHandler and returns the
// fully-populated Handler slice.
func Reflect(controllers ...AppHandler) ([]*Handler, error) {
	ctrs := make([]*Handler, len(controllers))
	var err error
	for i, c := range controllers {
		if ctrs[i], err = reflectController(c); err != nil {
			return nil, err
		}
	}
	return ctrs, nil
}

// reflectController calls Register() to get the group metadata, then
// inspects every exported method whose sole return type is *Route and
// appends the result to the Handler.
func reflectController(controller any) (*Handler, error) {
	r, ok := controller.(AppHandler)
	if !ok {
		return nil, fmt.Errorf("controller %v is missing Register method",
			reflect.TypeOf(controller).Elem())
	}

	ctr := r.Register()

	controllerType := reflect.TypeOf(controller)
	controllerValue := reflect.ValueOf(controller)

	for i := controllerType.NumMethod() - 1; i >= 0; i-- {
		method := controllerType.Method(i)

		if method.Type.NumOut() == 1 &&
			method.Type.Out(0).AssignableTo(reflect.TypeFor[*Route]()) {

			routeFn, ok := controllerValue.MethodByName(method.Name).
				Interface().(func() *Route)
			if !ok {
				continue
			}

			route := routeFn()
			route.SetPrefix(ctr.GetPrefix())
			if route.GetName() == "" {
				route.Name(strings.Replace(
					fmt.Sprintf("%v.%s", controllerType, method.Name), "*", "", 1,
				))
			}
			ctr.Routes = append(ctr.Routes, route)
		}
	}

	return ctr, nil
}
