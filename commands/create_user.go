package commands

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"os"

	"go.laravel.com/console"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/models"
)

// CreateUser adds a login for the web UI. The password comes from WIFIMON_NEW_PASSWORD,
// or a random one is generated and printed once...
type CreateUser struct {
	name  string
	email string
}

func (*CreateUser) Name() string        { return "user:create" }
func (*CreateUser) Description() string { return "Create a WifiMon login" }

func (u *CreateUser) Flags(flags *flag.FlagSet) {
	flags.StringVar(&u.name, "name", "Admin", "Display name")
	flags.StringVar(&u.email, "email", "", "Login email or username")
}

func (u *CreateUser) Run(ctx context.Context, c *console.Console) error {
	if u.email == "" {
		return errors.New("--email is required")
	}

	password := os.Getenv("WIFIMON_NEW_PASSWORD")
	generated := password == ""
	if generated {
		buf := make([]byte, 12)
		if _, err := rand.Read(buf); err != nil {
			return err
		}
		password = base64.RawURLEncoding.EncodeToString(buf)
	}

	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return err
	}
	user := models.User{Name: u.name, Email: u.email, Password: hashed}
	if err := model.Create(ctx, &user); err != nil {
		return err
	}

	c.Successf("User %s dibuat.", u.email)
	if generated {
		c.Infof("Password: %s", password)
	}
	return nil
}
