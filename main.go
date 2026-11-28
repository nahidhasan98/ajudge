package main

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/mux"
	"github.com/nahidhasan98/ajudge/apr"
	"github.com/nahidhasan98/ajudge/auth"
	"github.com/nahidhasan98/ajudge/backend"
	"github.com/nahidhasan98/ajudge/db"
	"github.com/nahidhasan98/ajudge/errorhandling"
	"github.com/nahidhasan98/ajudge/model"
	"github.com/nahidhasan98/ajudge/rank"
	"github.com/nahidhasan98/ajudge/user"
	"github.com/nahidhasan98/ajudge/vault"
	discordtexthook "github.com/nahidhasan98/discord-text-hook"
)

//go:embed assets
var assetsFS embed.FS

//go:embed frontend
var frontendFS embed.FS

func logMe(msg string) {
	defer errorhandling.Recovery()

	// innitializing webhook
	webhook := discordtexthook.NewDiscordTextHookService(vault.WebhookIDLogger, vault.WebhookTokenLogger)

	// sending msg to discord
	_, err := webhook.SendMessage(msg)
	errorhandling.Check(err)
}

func loggingMiddlewareTemp(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// read everything from the request here, NOT inside the goroutine:
		// gorilla sessions keeps a per-request map, and reading it from two goroutines
		// at once crashed the whole server with "concurrent map writes"
		session, _ := model.Store.Get(r, "mysession")
		username := session.Values["username"]
		msg := fmt.Sprintf("Time: %v\nIP     : %v\nIPF   : %v\nUser : %v\nURL : %v", time.Now(), r.RemoteAddr, r.Header.Get("X-FORWARDED-FOR"), username, r.RequestURI)

		go logMe(msg)

		// Call the next handler, which can be another middleware in the chain, or the final handler.
		next.ServeHTTP(w, r)
	})
}

// handlerLock serializes request handling.
// Handlers share global maps (model.Info, model.LanguagePack, model.PTitle ...); two requests
// writing them at the same time make Go abort the whole process ("concurrent map writes").
// Until that shared state is made per-request, only one handler runs at a time.
var handlerLock sync.Mutex

func serializeMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") { // static files don't touch shared state
			next.ServeHTTP(w, r)
			return
		}
		handlerLock.Lock()
		defer handlerLock.Unlock()
		next.ServeHTTP(w, r)
	})
}

func main() {
	// Initialize templates with embedded filesystem
	model.InitTemplates(frontendFS)

	// make sure the ID counter document exists (needed for register/submit/contest on a fresh DB)
	db.EnsureCounter()

	// using Gorilla mux router
	r := mux.NewRouter()

	// temporary logging for suspicious activity of the site
	r.Use(loggingMiddlewareTemp)
	r.Use(serializeMiddleware)

	auth.Init(r)
	user.Init(r, frontendFS)
	apr.Init(r, frontendFS)
	rank.Init(r)

	// for serving perspective pages
	r.HandleFunc("/", backend.Index)
	// r.PathPrefix("/rank").HandlerFunc(backend.Rank)
	r.HandleFunc("/about", backend.About)
	r.HandleFunc("/contact", backend.Contact)

	// r.HandleFunc("/register", backend.Register)
	r.PathPrefix("/verify-email/token=").HandlerFunc(backend.EmailVerifiation)

	// r.HandleFunc("/login", backend.Login)
	// r.HandleFunc("/logout", backend.Logout)
	r.PathPrefix("/profile").HandlerFunc(backend.Profile)

	r.PathPrefix("/reset").HandlerFunc(backend.Reset)
	r.PathPrefix("/passReset").HandlerFunc(backend.PassReset)

	r.HandleFunc("/problem", backend.Problem)
	r.PathPrefix("/problemView/").HandlerFunc(backend.ProblemView)
	r.PathPrefix("/origin/").HandlerFunc(backend.Origin)

	r.HandleFunc("/contest", backend.Contest)
	r.HandleFunc("/contest/create", backend.CreateContest)
	r.PathPrefix("/contestUpdate/").HandlerFunc(backend.ContestUpadte)
	r.PathPrefix("/contest/").HandlerFunc(backend.ContestGround)

	// XHR request
	r.HandleFunc("/checkLogin", backend.CheckLogin)
	r.PathPrefix("/check").HandlerFunc(backend.CheckDB)
	r.PathPrefix("/problemList").HandlerFunc(backend.ProblemList)
	r.PathPrefix("/userSubmission/").HandlerFunc(backend.GetUserSubmission)
	r.PathPrefix("/subHistory").HandlerFunc(backend.SubHistory)
	r.PathPrefix("/lang").HandlerFunc(backend.GetLanguage)
	r.HandleFunc("/submit", backend.Submit)
	r.HandleFunc("/submitC", backend.SubmitC)
	r.PathPrefix("/verdict/subID=").HandlerFunc(backend.Verdict)
	r.PathPrefix("/rejudge/subID=").HandlerFunc(backend.Rejudge)
	// r.PathPrefix("/listRank").HandlerFunc(backend.GetRankList)
	r.HandleFunc("/listContest", backend.GetContestList)
	r.PathPrefix("/problemSet/").HandlerFunc(backend.GetProblemSet)
	r.PathPrefix("/dataContest/").HandlerFunc(backend.GetContestData)
	r.PathPrefix("/captcha/").HandlerFunc(backend.GetCaptcha)
	r.HandleFunc("/getCombinedStandings", backend.GetCombinedStandings)

	// for testing any piece of code (Not essential for this site)
	r.HandleFunc("/test", backend.Test)

	// for serving images, javascripts & css files
	assetsSubFS, _ := fs.Sub(assetsFS, "assets")
	r.PathPrefix("/assets/").Handler(http.StripPrefix("/assets/", http.FileServer(http.FS(assetsSubFS))))

	// A Custom Page Not Found route
	r.NotFoundHandler = serializeMiddleware(http.HandlerFunc(backend.PageNotFound)) // mux middlewares do not wrap NotFoundHandler

	// printing a message for displaying that local server is running
	fmt.Println("Local Server is running on port 6001...")

	// for localhost server
	http.ListenAndServe(":6001", r)
}
