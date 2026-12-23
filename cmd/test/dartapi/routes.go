package dartapi

import "github.com/benoitkugler/gomacro/analysis/httpapi/test/echo"

func createUser(c echo.Context) error {
	var req CreateUserRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	return c.JSON(200, User{})
}

func getUser(c echo.Context) error {
	verbose := c.QueryParam("verbose")
	_ = verbose
	return c.JSON(200, User{})
}

func registerRoutes(e *echo.Echo) {
	e.POST("/users", createUser) // group: Users
	e.GET("/users/:id", getUser) // group: Users
}
