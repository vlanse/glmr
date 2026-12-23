package editor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cast"
	"github.com/vlanse/glmr/internal/util/request"
)

const (
	ideHost      = "127.0.0.1"
	ideFirstPort = 63342
	idePortCount = 11

	ideAboutPath = "/api/about"
	idePingPath  = "/api/glmr/ping"
	ideOpenPath  = "/api/glmr/mr"

	ideScanTime  = 3 * time.Second
	ideProbeTime = time.Second
	ideOpenTime  = 5 * time.Second
)

type ideInfo struct {
	port            int
	name            string
	pluginInstalled bool
}

type jetbrains struct {
	param               map[string]string
	pluginRepositoryURL string
	ports               []int
}

func newJetbrains(settings Integration, pluginRepositoryURL string, ports []int) integration {
	return jetbrains{
		param:               settings.Param,
		pluginRepositoryURL: pluginRepositoryURL,
		ports:               ports,
	}
}

func (j jetbrains) openMR(ctx context.Context, project Project, iid int64) error {
	if iid <= 0 {
		return fmt.Errorf("the %s integration opens a merge request, and none is given", KindJetBrainsBridge)
	}

	path, err := absolutePath(project.Path)
	if err != nil {
		return err
	}

	ide, err := j.checkHealth(ctx)
	if err != nil {
		return err
	}

	return j.callBridge(ctx, ide.port, path, iid, j.param[ParamCheckout])
}

func (j jetbrains) status(ctx context.Context) error {
	_, err := j.checkHealth(ctx)
	return err
}

func (j jetbrains) checkHealth(ctx context.Context) (ideInfo, error) {
	ide, ok := j.find(ctx)
	if !ok {
		return ideInfo{}, errors.New("no JetBrains IDE is running")
	}
	if !ide.pluginInstalled {
		return ide, fmt.Errorf("the GLMR Bridge plugin is not installed in %s: add the plugin repository %s (Settings | Plugins | Manage Plugin Repositories)", ide.name, j.pluginRepositoryURL)
	}
	return ide, nil
}

// find goes through the ports: an IDE with the plugin wins, the first one without it is returned
// when there is no such
func (j jetbrains) find(ctx context.Context) (ideInfo, bool) {
	ctx, cancel := context.WithTimeout(ctx, ideScanTime)
	defer cancel()

	var running *ideInfo
	for _, port := range j.ports {
		info := ideInfo{port: port}

		if status, body, err := j.probe(ctx, port, idePingPath); err == nil && status == http.StatusOK {
			info.pluginInstalled = jsonField(body, "version") != ""
		}

		if status, body, err := j.probe(ctx, port, ideAboutPath); err == nil && status == http.StatusOK {
			info.name = jsonField(body, "name")
		}

		switch {
		case info.pluginInstalled:
			return info, true
		case info.name != "" && running == nil:
			running = &info
		}
	}

	if running != nil {
		return *running, true
	}
	return ideInfo{}, false
}

func (j jetbrains) callBridge(ctx context.Context, port int, projectPath string, iid int64, checkout string) error {
	ctx, cancel := context.WithTimeout(ctx, ideOpenTime)
	defer cancel()

	query := []string{"project", projectPath, "iid", strconv.FormatInt(iid, 10)}
	if checkout != "" {
		query = append(query, "checkout", checkout)
	}

	status, body, err := get(ctx, request.WithQuery(ideURL(port, ideOpenPath), query...))
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("the IDE did not answer in time")
	case err != nil:
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return fmt.Errorf("the IDE did not answer: %w", err)
	case status != http.StatusOK:
		return fmt.Errorf("the IDE did not open the merge request: %s", refusal(status, body))
	}
	return nil
}

func (j jetbrains) probe(ctx context.Context, port int, path string) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, ideProbeTime)
	defer cancel()

	return get(ctx, ideURL(port, path))
}

func ideURL(port int, path string) string {
	return fmt.Sprintf("http://%s:%d%s", ideHost, port, path)
}

// get brings the status back as it is: the IDE's refusals say something, they are not errors here
func get(ctx context.Context, rawURL string) (int, []byte, error) {
	body, err := request.GET(ctx, rawURL, nil)
	var refused *request.StatusError
	switch {
	case errors.As(err, &refused):
		return refused.Code, body, nil
	case err != nil:
		return 0, nil, err
	}
	return http.StatusOK, body, nil
}

// refusal is the text of an answer that is not OK: the bridge reports in JSON, the IDE's own
// errors come as an HTML page
func refusal(status int, body []byte) string {
	text := http.StatusText(status)
	message := responseMessage(status, body)
	if message == text {
		return text
	}
	return fmt.Sprintf("%s: %s", text, message)
}

func responseMessage(status int, body []byte) string {
	var payload struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err == nil && payload.Error != "" {
		return payload.Error
	}
	if match := htmlMessage.FindSubmatch(body); match != nil {
		if text := strings.TrimSpace(html.UnescapeString(string(match[1]))); text != "" {
			return text
		}
	}
	return http.StatusText(status)
}

var htmlMessage = regexp.MustCompile(`<p[^>]*>([^<]*)</p>`)

func jsonField(body []byte, name string) string {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return ""
	}
	return cast.ToString(payload[name])
}
