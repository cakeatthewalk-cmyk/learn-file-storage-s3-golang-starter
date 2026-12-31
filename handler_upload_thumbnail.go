package main

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/bootdotdev/learn-file-storage-s3-golang-starter/internal/auth"
	"github.com/google/uuid"
)

func (cfg *apiConfig) handlerUploadThumbnail(w http.ResponseWriter, r *http.Request) {
	videoIDString := r.PathValue("videoID")
	videoID, err := uuid.Parse(videoIDString)
	const maxMemory = 10 << 20
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid ID", err)
		return
	}

	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Couldn't find JWT", err)
		return
	}

	userID, err := auth.ValidateJWT(token, cfg.jwtSecret)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Couldn't validate JWT", err)
		return
	}

	err = r.ParseMultipartForm(maxMemory)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Could not parse data", err)
		return
	}
	file, fileHeader, err := r.FormFile("thumbnail")
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "problem with the file", err)
		return
	}
	defer file.Close()
	mediaType := fileHeader.Header.Get("Content-Type")

	mimeType, _, err := mime.ParseMediaType(mediaType)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Could not parse content header", err)
		return
	}
	if mimeType != "image/png" && mimeType != "image/jpg" {
		respondWithError(w, http.StatusBadRequest, "Only png and jpg are valid", fmt.Errorf("Wrong type of image"))
		return
	}

	vid, err := cfg.db.GetVideo(videoID)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "could not find video", err)
		return
	}
	if vid.UserID != userID {
		respondWithError(w, http.StatusUnauthorized, "Unauthorized", fmt.Errorf("not authorized"))
		return
	}
	parts := strings.Split(mediaType, "/")
	if len(parts) != 2 {
		respondWithError(w, http.StatusBadRequest, "Wrong content-type", fmt.Errorf("Content-type not good"))
		return
	}
	mediaType = parts[1]
	key := make([]byte, 32)
	rand.Read(key)
	fn := base64.RawURLEncoding.EncodeToString(key)
	filePath := filepath.Join(cfg.assetsRoot, fn+"."+mediaType)
	osFile, err := os.Create(filePath)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Upload error", fmt.Errorf("Could not create file."))
		return
	}
	defer osFile.Close()
	_, err = io.Copy(osFile, file)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Upload error", fmt.Errorf("Could not copy data."))
		return
	}
	thumbURL := fmt.Sprintf("http://localhost:%v/assets/%v.%v", cfg.port, fn, mediaType)
	vid.ThumbnailURL = &thumbURL

	err = cfg.db.UpdateVideo(vid)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "could not update video", err)
		return
	}

	respondWithJSON(w, http.StatusOK, vid)
}
