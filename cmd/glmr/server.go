package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/swaggest/swgui/v5emb"
	"github.com/vlanse/glmr/internal"
	"github.com/vlanse/glmr/internal/jetbrains"
	"github.com/vlanse/glmr/internal/util/swagger"
	"google.golang.org/grpc"
)

var (
	grpcServerEndpoint = "localhost:10002"
	httpServerEndpoint = "localhost:8082"

	pluginRepositoryDir  = "/jetbrains"
	pluginRepositoryPath = pluginRepositoryDir + "/plugins.xml"
	pluginRepositoryURL  = "http://" + httpServerEndpoint + pluginRepositoryPath

	// the API changes the editor command via the settings, so it must not be reachable
	// from arbitrary websites: only loopback hosts and origins are let in
	loopbackHost = regexp.MustCompile(`^(localhost|127\.0\.0\.1|\[::1])(:\d+)?$`)
)

func runGrpcServer(srv *grpc.Server) error {
	addr := grpcServerEndpoint
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("open web-ui port on %s: %w", addr, err)
	}

	go func() {
		log.Fatal(srv.Serve(listener))
	}()

	return nil
}

func serveGrpcGateway(mux *runtime.ServeMux) error {
	sw := internal.SwaggerContent

	swaggerMerger := swagger.NewMerger(internal.Name)
	_ = fs.WalkDir(sw, ".", func(path string, d fs.DirEntry, err error) error {
		if !d.IsDir() && strings.HasSuffix(path, "swagger.json") {
			data, err := sw.ReadFile(path)
			if err != nil {
				log.Printf("read embedded swagger file %s: %v", path, err)
				return nil
			}
			if err = swaggerMerger.AddFile(bytes.NewReader(data)); err != nil {
				log.Printf("merge swagger file %s: %v", path, err)
			}
		}
		return nil
	})

	swaggerData, err := swaggerMerger.Content()
	if err != nil {
		log.Printf("build merged swagger: %v", err)
	}
	if err := mux.HandlePath(
		http.MethodGet,
		"/swagger/swagger.json",
		func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(swaggerData)
		},
	); err != nil {
		return err
	}

	h := v5emb.New(
		internal.Name,
		fmt.Sprintf("http://%s/swagger/swagger.json", httpServerEndpoint),
		"/docs/",
	)
	if err := mux.HandlePath(
		http.MethodGet,
		"/docs/{content}",
		func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
			h.ServeHTTP(w, r)
		},
	); err != nil {
		return err
	}
	return nil
}

func servePluginRepository(mux *runtime.ServeMux) error {
	repo, err := jetbrains.NewRepository("http://" + httpServerEndpoint + pluginRepositoryDir)
	if err != nil {
		return err
	}

	if err = mux.HandlePath(
		http.MethodGet, pluginRepositoryDir+"/{name}",
		func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
			repo.ServeHTTP(w, r)
		},
	); err != nil {
		return err
	}

	return nil
}

// guardMiddleware lets the API be called only from the machine itself: requests with
// a foreign Host or Origin are rejected (not merely hidden by CORS, the browser sends
// "simple" requests anyway), the loopback ones - the embedded UI and local dev servers -
// get permissive CORS headers.
func guardMiddleware(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !loopbackHost.MatchString(r.Host) {
			http.Error(w, "only loopback hosts are allowed", http.StatusForbidden)
			return
		}

		if origin := r.Header.Get("Origin"); origin != "" {
			if !isLoopbackOrigin(origin) {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}

			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE")
			w.Header().Set("Access-Control-Allow-Headers", "Accept, Content-Type, Content-Length, Accept-Encoding, Authorization, ResponseType")
		}
		if r.Method == "OPTIONS" {
			return
		}
		h.ServeHTTP(w, r)
	})
}

func isLoopbackOrigin(origin string) bool {
	u, err := url.Parse(origin)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && loopbackHost.MatchString(u.Host)
}

func serveFrontend(mux *runtime.ServeMux) error {
	content, err := fs.Sub(internal.FrontendContent, "ui/dist")
	if err != nil {
		log.Fatalln(err)
	}

	if err = mux.HandlePath(
		http.MethodGet, "/{content}",
		func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
			http.FileServer(http.FS(content)).ServeHTTP(w, r)
		},
	); err != nil {
		return err
	}

	if err = mux.HandlePath(
		http.MethodGet, "/assets/{content}",
		func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
			http.FileServer(http.FS(content)).ServeHTTP(w, r)
		},
	); err != nil {
		return err
	}
	return nil
}

func runServer(srv *grpc.Server, mux *runtime.ServeMux) error {
	if err := runGrpcServer(srv); err != nil {
		return err
	}

	if err := serveGrpcGateway(mux); err != nil {
		return err
	}

	if err := servePluginRepository(mux); err != nil {
		return err
	}

	if err := serveFrontend(mux); err != nil {
		return err
	}

	return http.ListenAndServe(httpServerEndpoint, guardMiddleware(mux))
}
