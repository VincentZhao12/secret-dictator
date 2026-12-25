package main

import (
	"log"
	"net/http"
	"os"

	"github.com/VincentZhao12/secret-hitler/backend/internal/arena"
	"github.com/VincentZhao12/secret-hitler/backend/internal/envs"
	"github.com/VincentZhao12/secret-hitler/backend/internal/game"
	"github.com/VincentZhao12/secret-hitler/backend/internal/routes"
)

func main() {
	env := envs.GetEnv()
	m := game.NewManager()
	r := routes.SetupRouter(m, env)
	addr := ":8080"
	if env == envs.Development && os.Getenv("LOCAL_ARENA") == "1" {
		addr = "127.0.0.1:8081"
		r = arena.Local(r)
	}
	log.Println("Listening on", addr)
	log.Fatal(http.ListenAndServe(addr, r))
}
