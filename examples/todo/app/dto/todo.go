package dto

// Todo is an application DTO shared by REST and GraphQL. Database models and
// protobuf messages can evolve independently of this public application shape.
type Todo struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// NewTodo is shared input; validation belongs in TodoService so every transport
// applies the same rules, including callers that do not use JSON binding.
type NewTodo struct {
	Text string `json:"text"`
}
