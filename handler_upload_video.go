package main

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/bootdotdev/learn-file-storage-s3-golang-starter/internal/auth"
	"github.com/google/uuid"
)

func (cfg *apiConfig) handlerUploadVideo(w http.ResponseWriter, r *http.Request) {
	const uploadLimit = 1 << 30

	r.Body = http.MaxBytesReader(w, r.Body, uploadLimit)

	// get video id from pathvalue
	videoID, err := uuid.Parse(r.PathValue("videoID"))
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "could not parse video id", err)
		return
	}

	//get user id (token then id)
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

	// get the video record from db
	dbVideo, err := cfg.db.GetVideo(videoID)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Could not find video", err)
		return
	}

	if dbVideo.UserID != userID {
		respondWithError(w, http.StatusUnauthorized, "Not the right user", fmt.Errorf("Not the right user"))
		return
	}

	// get file from request
	fl, fh, err := r.FormFile("video")
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Could not read video", err)
		return
	}
	defer fl.Close()

	mediaType, _, err := mime.ParseMediaType(fh.Header.Get("Content-Type"))
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Could not get content type", err)
		return
	}
	if mediaType != "video/mp4" {
		respondWithError(w, http.StatusBadRequest, "Not a video", fmt.Errorf("Not a video"))
		return
	}

	// create temp file
	const tempFileName = "tubely-upload.mp4"
	tempFile, err := os.CreateTemp("", tempFileName)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Could not create temp file", err)
		return
	}
	defer os.Remove(tempFile.Name())
	defer tempFile.Close()
	_, err = io.Copy(tempFile, fl)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Could not copy to temp file", err)
		return
	}

	// write to s3
	_, err = tempFile.Seek(0, io.SeekStart)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Could not seek", err)
		return
	}

	buck := cfg.s3Bucket
	key := make([]byte, 32)
	_, err = rand.Read(key)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Could not make rand key", err)
		return
	}

	fn := base64.RawURLEncoding.EncodeToString(key) + ".mp4"
	inp := s3.PutObjectInput{
		Bucket:      &buck,
		Key:         &fn,
		ContentType: &mediaType,
		Body:        tempFile,
	}
	_, err = cfg.s3Client.PutObject(r.Context(), &inp)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Could not upload to aws", err)
		return
	}

	// update database to match the new url
	vidURL := fmt.Sprintf("https://%v.s3.%v.amazonaws.com/%v", cfg.s3Bucket, cfg.s3Region, fn)
	dbVideo.VideoURL = &vidURL
	err = cfg.db.UpdateVideo(dbVideo)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Could not write url to db", err)
		return
	}

	respondWithJSON(w, http.StatusOK, dbVideo)
}
