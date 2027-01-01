package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"

	md "github.com/JohannesKaufmann/html-to-markdown"
)

type Article struct {
	Content struct {
		Rendered string `json:"rendered"`
	} `json:"content"`
}

func GetArticle(id int) (string, error) {
	client := &http.Client{}
	req, err := http.NewRequest("GET", fmt.Sprintf("http://10.11.12.90:8083/?rest_route=/wp/v2/posts/%d", id), nil)
	if err != nil {
		return "", err
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	bodyText, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var article Article
	err = json.Unmarshal(bodyText, &article)
	if err != nil {
		return "", err
	}
	return article.Content.Rendered, nil
}

func GetMarkdown(html string) (string, error) {
	converter := md.NewConverter("", true, nil)
	return converter.ConvertString(html)
}

func RemoveImages(input string) string {
	return regexp.MustCompile(`!\[.*?\]\((.*?)\)`).ReplaceAllString(input, "")
}

type ExtensionPointRequest struct {
	Point  string `json:"point"`
	Params struct {
		AppID        string                 `json:"app_id"`
		ToolVariable string                 `json:"tool_variable"`
		Inputs       map[string]interface{} `json:"inputs"`
		Query        string                 `json:"query"`
	} `json:"params"`
}

type UserQuery struct {
	Flagged bool                   `json:"flagged"`
	Action  string                 `json:"action"`
	Inputs  map[string]interface{} `json:"inputs"`
	Query   string                 `json:"query"`
}

func main() {
	log.Fatal(http.ListenAndServe(":8084", http.HandlerFunc(serveDify)))
}

func serveDify(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if err := recover(); err != nil {
			if err == http.ErrAbortHandler {
				panic(err)
			}
			log.Printf("HTTP handler panic: %v", err)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}()
	log.Printf("%s %s", r.Method, r.URL.Path)

	const endpoint = "/new-api-for-dify"
	if r.Method != http.MethodPost {
		notFound(w)
		return
	}
	if r.URL.Path == endpoint+"/" {
		redirectSlash(w, r, endpoint)
		return
	}
	if r.URL.Path != endpoint {
		notFound(w)
		return
	}

	var req ExtensionPointRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		// A decode failure commits the 400 before writing the error object.
		data, _ := json.Marshal(map[string]string{"error": err.Error()})
		w.WriteHeader(http.StatusBadRequest)
		w.Write(data)
		return
	}

	articleId, ok := req.Params.Inputs["article"]
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing article id"})
		return
	}

	value, ok := articleId.(string)
	if !ok {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	id, err := strconv.Atoi(value)
	if err != nil {
		fmt.Println("转换错误:", err)
	} else {
		fmt.Printf("转换成功: %d\n", id)
	}

	html, err := GetArticle(id)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	markdown, err := GetMarkdown(html)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	var userPayload UserQuery
	userPayload.Flagged = true
	userPayload.Action = "overrided"
	userPayload.Inputs = map[string]interface{}{
		"article": RemoveImages(markdown),
	}
	userPayload.Query = req.Params.Query

	writeJSON(w, http.StatusOK, userPayload)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	w.Write(data)
}

func notFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusNotFound)
	io.WriteString(w, "404 page not found")
}

// Preserve the query and a reverse proxy's mount point when fixing a slash.
func redirectSlash(w http.ResponseWriter, r *http.Request, target string) {
	u := *r.URL
	u.Path = target
	if prefix := path.Clean(r.Header.Get("X-Forwarded-Prefix")); prefix != "." {
		prefix = strings.Map(func(c rune) rune {
			if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '/' || c == '-' {
				return c
			}
			return -1
		}, prefix)
		u.Path = path.Join("/", prefix, target)
		if strings.HasSuffix(target, "/") && u.Path != "/" {
			u.Path += "/"
		}
	}
	code := http.StatusTemporaryRedirect
	if r.Method == http.MethodGet {
		code = http.StatusMovedPermanently
	}
	http.Redirect(w, r, u.String(), code)
}
