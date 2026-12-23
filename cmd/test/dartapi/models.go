package dartapi

// UserID is a named basic type whose JSON helpers live in predefined.dart.
type UserID int64

type User struct {
	ID     UserID
	Name   string
	Active bool
}

type CreateUserRequest struct {
	Name string
}
