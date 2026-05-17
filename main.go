package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	dataDir     = "./data"
	capsulesDir = "./data/capsules"
	summaryDir  = "./data/summaries"
	staticDir   = "./static"
	secretKey   = "time-capsule-secret-key-2024"
)

type Capsule struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Content       string   `json:"content"`
	Images        []string `json:"images"`
	SealTime      int64    `json:"sealTime"`
	OpenTime      int64    `json:"openTime"`
	OpenMethod    string   `json:"openMethod"`
	Password      string   `json:"password,omitempty"`
	Location      string   `json:"location,omitempty"`
	Latitude      float64  `json:"latitude,omitempty"`
	Longitude     float64  `json:"longitude,omitempty"`
	IsTimeHidden  bool     `json:"isTimeHidden,omitempty"`
	IsSealed      bool     `json:"isSealed"`
	IsOpen        bool     `json:"isOpen"`
	ShareToken    string   `json:"shareToken,omitempty"`
	CreatedAt     int64    `json:"createdAt"`
}

type EncryptedCapsule struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	EncryptedData  string   `json:"encryptedData"`
	Images         []string `json:"images"`
	SealTime       int64    `json:"sealTime"`
	OpenTime       int64    `json:"openTime"`
	OpenMethod     string   `json:"openMethod"`
	PasswordHash   string   `json:"passwordHash,omitempty"`
	Location       string   `json:"location,omitempty"`
	Latitude       float64  `json:"latitude,omitempty"`
	Longitude      float64  `json:"longitude,omitempty"`
	IsTimeHidden   bool     `json:"isTimeHidden,omitempty"`
	IsSealed       bool     `json:"isSealed"`
	IsOpen         bool     `json:"isOpen"`
	ShareToken     string   `json:"shareToken,omitempty"`
	HMAC           string   `json:"hmac"`
	Nonce          string   `json:"nonce"`
	CreatedAt      int64    `json:"createdAt"`
}

type AnnualSummary struct {
	ID        string `json:"id"`
	Year      int    `json:"year"`
	Harvest   string `json:"harvest"`
	Challenge string `json:"challenge"`
	Regret    string `json:"regret"`
	Goal      string `json:"goal"`
	CreatedAt int64  `json:"createdAt"`
}

var (
	capsuleLock sync.RWMutex
	summaryLock sync.RWMutex
)

func init() {
	os.MkdirAll(dataDir, 0755)
	os.MkdirAll(capsulesDir, 0755)
	os.MkdirAll(summaryDir, 0755)
}

func generateID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func generateNonce() string {
	b := make([]byte, 16)
	rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

func deriveKeyBase(password string, nonce string) []byte {
	h := sha256.New()
	h.Write([]byte(password + nonce + secretKey))
	return h.Sum(nil)
}

func generateKeystream(baseKey []byte, length int) []byte {
	keystream := make([]byte, 0, length)
	counter := uint64(0)
	for len(keystream) < length {
		h := sha256.New()
		h.Write(baseKey)
		counterBytes := make([]byte, 8)
		for i := 0; i < 8; i++ {
			counterBytes[i] = byte(counter >> (8 * i))
		}
		h.Write(counterBytes)
		block := h.Sum(nil)
		keystream = append(keystream, block...)
		counter++
	}
	return keystream[:length]
}

func xorEncryptDecrypt(data []byte, keystream []byte) []byte {
	result := make([]byte, len(data))
	for i := range data {
		result[i] = data[i] ^ keystream[i]
	}
	return result
}

func computeHMAC(data string, key []byte) string {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

func encryptCapsuleData(content string, password string) (string, string, string, error) {
	nonce := generateNonce()
	baseKey := deriveKeyBase(password, nonce)
	contentBytes := []byte(content)
	keystream := generateKeystream(baseKey, len(contentBytes))
	encrypted := xorEncryptDecrypt(contentBytes, keystream)
	encryptedBase64 := base64.StdEncoding.EncodeToString(encrypted)
	hmac := computeHMAC(encryptedBase64+nonce, baseKey)
	return encryptedBase64, nonce, hmac, nil
}

func decryptCapsuleData(encryptedData string, nonce string, hmacStr string, password string) (string, error) {
	baseKey := deriveKeyBase(password, nonce)
	expectedHMAC := computeHMAC(encryptedData+nonce, baseKey)
	if expectedHMAC != hmacStr {
		return "", fmt.Errorf("HMAC verification failed")
	}
	encrypted, err := base64.StdEncoding.DecodeString(encryptedData)
	if err != nil {
		return "", err
	}
	keystream := generateKeystream(baseKey, len(encrypted))
	decrypted := xorEncryptDecrypt(encrypted, keystream)
	return string(decrypted), nil
}

func hashPassword(password string) string {
	h := sha256.New()
	h.Write([]byte(password + secretKey))
	return hex.EncodeToString(h.Sum(nil))
}

func haversineDistance(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadius = 6371000.0
	lat1Rad := lat1 * math.Pi / 180.0
	lat2Rad := lat2 * math.Pi / 180.0
	deltaLat := (lat2 - lat1) * math.Pi / 180.0
	deltaLon := (lon2 - lon1) * math.Pi / 180.0
	a := math.Sin(deltaLat/2)*math.Sin(deltaLat/2) +
		math.Cos(lat1Rad)*math.Cos(lat2Rad)*
			math.Sin(deltaLon/2)*math.Sin(deltaLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadius * c
}

func getApproxYearsFromNow(openTime int64) string {
	now := time.Now().Unix()
	diff := openTime - now
	if diff <= 0 {
		return "即将开启"
	}
	years := float64(diff) / (365.25 * 24 * 3600)
	if years < 1 {
		months := int(years * 12)
		if months <= 0 {
			return "约1个月内开启"
		}
		return fmt.Sprintf("约%d个月后开启", months)
	}
	return fmt.Sprintf("约%.1f年后开启", years)
}

func saveCapsule(capsule EncryptedCapsule) error {
	capsuleLock.Lock()
	defer capsuleLock.Unlock()
	data, err := json.MarshalIndent(capsule, "", "  ")
	if err != nil {
		return err
	}
	return ioutil.WriteFile(filepath.Join(capsulesDir, capsule.ID+".json"), data, 0644)
}

func loadCapsule(id string) (*EncryptedCapsule, error) {
	capsuleLock.RLock()
	defer capsuleLock.RUnlock()
	data, err := ioutil.ReadFile(filepath.Join(capsulesDir, id+".json"))
	if err != nil {
		return nil, err
	}
	var capsule EncryptedCapsule
	err = json.Unmarshal(data, &capsule)
	return &capsule, err
}

func loadAllCapsules() ([]EncryptedCapsule, error) {
	capsuleLock.RLock()
	defer capsuleLock.RUnlock()
	files, err := ioutil.ReadDir(capsulesDir)
	if err != nil {
		return nil, err
	}
	var capsules []EncryptedCapsule
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".json") {
			data, err := ioutil.ReadFile(filepath.Join(capsulesDir, f.Name()))
			if err != nil {
				continue
			}
			var capsule EncryptedCapsule
			if json.Unmarshal(data, &capsule) == nil {
				capsules = append(capsules, capsule)
			}
		}
	}
	sort.Slice(capsules, func(i, j int) bool {
		return capsules[i].CreatedAt > capsules[j].CreatedAt
	})
	return capsules, nil
}

func saveSummary(summary AnnualSummary) error {
	summaryLock.Lock()
	defer summaryLock.Unlock()
	data, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return err
	}
	return ioutil.WriteFile(filepath.Join(summaryDir, summary.ID+".json"), data, 0644)
}

func loadAllSummaries() ([]AnnualSummary, error) {
	summaryLock.RLock()
	defer summaryLock.RUnlock()
	files, err := ioutil.ReadDir(summaryDir)
	if err != nil {
		return nil, err
	}
	var summaries []AnnualSummary
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".json") {
			data, err := ioutil.ReadFile(filepath.Join(summaryDir, f.Name()))
			if err != nil {
				continue
			}
			var summary AnnualSummary
			if json.Unmarshal(data, &summary) == nil {
				summaries = append(summaries, summary)
			}
		}
	}
	sort.Slice(summaries, func(i, j int) bool {
		return summaries[i].Year > summaries[j].Year
	})
	return summaries, nil
}

func enableCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
}

func handleCreateCapsule(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	var req struct {
		Title        string   `json:"title"`
		Content      string   `json:"content"`
		Images       []string `json:"images"`
		OpenTime     int64    `json:"openTime"`
		OpenMethod   string   `json:"openMethod"`
		Password     string   `json:"password"`
		Location     string   `json:"location"`
		Latitude     float64  `json:"latitude"`
		Longitude    float64  `json:"longitude"`
		IsTimeHidden bool     `json:"isTimeHidden"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	now := time.Now().Unix()
	contentData, _ := json.Marshal(map[string]interface{}{
		"content": req.Content,
		"images":  req.Images,
	})
	encryptedData, nonce, hmacStr, err := encryptCapsuleData(string(contentData), req.Password)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	capsule := EncryptedCapsule{
		ID:            generateID(),
		Title:         req.Title,
		EncryptedData: encryptedData,
		Images:        []string{},
		SealTime:      now,
		OpenTime:      req.OpenTime,
		OpenMethod:    req.OpenMethod,
		PasswordHash:  hashPassword(req.Password),
		Location:      req.Location,
		Latitude:      req.Latitude,
		Longitude:     req.Longitude,
		IsTimeHidden:  req.IsTimeHidden,
		IsSealed:      true,
		IsOpen:        false,
		HMAC:          hmacStr,
		Nonce:         nonce,
		CreatedAt:     now,
	}
	if err := saveCapsule(capsule); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "id": capsule.ID})
}

func handleGetCapsule(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/capsule/")
	capsule, err := loadCapsule(id)
	if err != nil {
		http.Error(w, "Capsule not found", http.StatusNotFound)
		return
	}
	response := map[string]interface{}{
		"id":           capsule.ID,
		"title":        capsule.Title,
		"sealTime":     capsule.SealTime,
		"openTime":     capsule.OpenTime,
		"openMethod":   capsule.OpenMethod,
		"location":     capsule.Location,
		"latitude":     capsule.Latitude,
		"longitude":    capsule.Longitude,
		"isTimeHidden": capsule.IsTimeHidden,
		"isSealed":     capsule.IsSealed,
		"isOpen":       capsule.IsOpen,
		"createdAt":    capsule.CreatedAt,
	}
	if capsule.IsTimeHidden && !capsule.IsOpen {
		response["approxOpenTime"] = getApproxYearsFromNow(capsule.OpenTime)
	}
	now := time.Now().Unix()
	canAutoOpen := capsule.OpenMethod == "date" && now >= capsule.OpenTime
	if capsule.IsOpen || canAutoOpen {
		if !capsule.IsOpen {
			capsule.IsOpen = true
			saveCapsule(*capsule)
		}
		var contentData map[string]interface{}
		json.Unmarshal([]byte(`{"content":"","images":[]}`), &contentData)
		password := r.URL.Query().Get("password")
		if capsule.OpenMethod == "password" || password != "" {
			decrypted, err := decryptCapsuleData(capsule.EncryptedData, capsule.Nonce, capsule.HMAC, password)
			if err == nil {
				json.Unmarshal([]byte(decrypted), &contentData)
			}
		} else {
			decrypted, err := decryptCapsuleData(capsule.EncryptedData, capsule.Nonce, capsule.HMAC, "")
			if err == nil {
				json.Unmarshal([]byte(decrypted), &contentData)
			}
		}
		response["content"] = contentData["content"]
		response["images"] = contentData["images"]
		response["isOpen"] = true
	}
	json.NewEncoder(w).Encode(response)
}

func handleUnlockCapsule(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/unlock/")
	var req struct {
		Password  string  `json:"password"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	capsule, err := loadCapsule(id)
	if err != nil {
		http.Error(w, "Capsule not found", http.StatusNotFound)
		return
	}
	if capsule.OpenMethod == "location" {
		if capsule.Latitude == 0 && capsule.Longitude == 0 {
			if req.Password != "" && hashPassword(req.Password) == capsule.PasswordHash {
			} else {
				json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": "位置坐标未设置，请使用密码解锁"})
				return
			}
		} else {
			distance := haversineDistance(req.Latitude, req.Longitude, capsule.Latitude, capsule.Longitude)
			if distance > 100 {
				json.NewEncoder(w).Encode(map[string]interface{}{
					"success":  false,
					"error":    fmt.Sprintf("距离目标位置%.0f米，需在100米以内才能解锁", distance),
					"distance": distance,
				})
				return
			}
		}
	} else if capsule.OpenMethod == "password" {
		if hashPassword(req.Password) != capsule.PasswordHash {
			json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": "密码错误"})
			return
		}
	}
	capsule.IsOpen = true
	saveCapsule(*capsule)
	decrypted, err := decryptCapsuleData(capsule.EncryptedData, capsule.Nonce, capsule.HMAC, req.Password)
	if err != nil {
		decrypted, err = decryptCapsuleData(capsule.EncryptedData, capsule.Nonce, capsule.HMAC, "")
		if err != nil {
			json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": "解密失败"})
			return
		}
	}
	var contentData map[string]interface{}
	json.Unmarshal([]byte(decrypted), &contentData)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"content": contentData["content"],
		"images":  contentData["images"],
	})
}

func handleListCapsules(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	capsules, err := loadAllCapsules()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	now := time.Now().Unix()
	var result []map[string]interface{}
	for _, c := range capsules {
		item := map[string]interface{}{
			"id":           c.ID,
			"title":        c.Title,
			"sealTime":     c.SealTime,
			"openTime":     c.OpenTime,
			"openMethod":   c.OpenMethod,
			"isTimeHidden": c.IsTimeHidden,
			"isSealed":     c.IsSealed,
			"isOpen":       c.IsOpen,
			"createdAt":    c.CreatedAt,
		}
		if c.IsTimeHidden && !c.IsOpen {
			item["approxOpenTime"] = getApproxYearsFromNow(c.OpenTime)
			delete(item, "openTime")
		}
		canAutoOpen := c.OpenMethod == "date" && now >= c.OpenTime
		if c.IsOpen || canAutoOpen {
			if !c.IsOpen {
				c.IsOpen = true
				saveCapsule(c)
				item["isOpen"] = true
			}
		}
		result = append(result, item)
	}
	json.NewEncoder(w).Encode(result)
}

func handleCreateShare(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/share/")
	capsule, err := loadCapsule(id)
	if err != nil {
		http.Error(w, "Capsule not found", http.StatusNotFound)
		return
	}
	if !capsule.IsOpen {
		http.Error(w, "Capsule not opened", http.StatusBadRequest)
		return
	}
	token := generateID()
	capsule.ShareToken = token
	saveCapsule(*capsule)
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "token": token, "url": "/share.html?token=" + token})
}

func handleGetSharedCapsule(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	token := r.URL.Query().Get("token")
	capsules, _ := loadAllCapsules()
	for _, c := range capsules {
		if c.ShareToken == token {
			decrypted, err := decryptCapsuleData(c.EncryptedData, c.Nonce, c.HMAC, "")
			if err != nil {
				json.NewEncoder(w).Encode(map[string]interface{}{"error": "Failed to decrypt"})
				return
			}
			var contentData map[string]interface{}
			json.Unmarshal([]byte(decrypted), &contentData)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"title":   c.Title,
				"content": contentData["content"],
				"images":  contentData["images"],
			})
			return
		}
	}
	http.Error(w, "Not found", http.StatusNotFound)
}

func handleCreateSummary(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	var req struct {
		Year      int    `json:"year"`
		Harvest   string `json:"harvest"`
		Challenge string `json:"challenge"`
		Regret    string `json:"regret"`
		Goal      string `json:"goal"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	summary := AnnualSummary{
		ID:        generateID(),
		Year:      req.Year,
		Harvest:   req.Harvest,
		Challenge: req.Challenge,
		Regret:    req.Regret,
		Goal:      req.Goal,
		CreatedAt: time.Now().Unix(),
	}
	if err := saveSummary(summary); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "id": summary.ID})
}

func handleListSummaries(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	summaries, err := loadAllSummaries()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(summaries)
}

func handleStats(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	capsules, _ := loadAllCapsules()
	now := time.Now()
	thisYear := now.Year()
	yearsAhead, _ := strconv.Atoi(r.URL.Query().Get("years"))
	if yearsAhead <= 0 {
		yearsAhead = 5
	}
	total := len(capsules)
	thisYearCount := 0
	futureCount := 0
	futureCapsules := []map[string]interface{}{}
	for _, c := range capsules {
		createdYear := time.Unix(c.CreatedAt, 0).Year()
		if createdYear == thisYear {
			thisYearCount++
		}
		openYear := time.Unix(c.OpenTime, 0).Year()
		if openYear > thisYear && openYear <= thisYear+yearsAhead {
			futureCount++
			futureItem := map[string]interface{}{
				"title": c.Title,
				"year":  openYear,
			}
			if c.IsTimeHidden {
				futureItem["approxOpenTime"] = getApproxYearsFromNow(c.OpenTime)
			} else {
				futureItem["openTime"] = c.OpenTime
			}
			futureCapsules = append(futureCapsules, futureItem)
		}
	}
	openedCount := 0
	for _, c := range capsules {
		if c.IsOpen {
			openedCount++
		}
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"total":         total,
		"thisYear":      thisYearCount,
		"futureCount":   futureCount,
		"opened":        openedCount,
		"futurePreview": futureCapsules,
	})
}

func main() {
	fs := http.FileServer(http.Dir(staticDir))
	http.Handle("/", fs)
	http.HandleFunc("/api/capsule", handleCreateCapsule)
	http.HandleFunc("/api/capsule/", handleGetCapsule)
	http.HandleFunc("/api/unlock/", handleUnlockCapsule)
	http.HandleFunc("/api/capsules", handleListCapsules)
	http.HandleFunc("/api/share/", handleCreateShare)
	http.HandleFunc("/api/shared", handleGetSharedCapsule)
	http.HandleFunc("/api/summary", handleCreateSummary)
	http.HandleFunc("/api/summaries", handleListSummaries)
	http.HandleFunc("/api/stats", handleStats)
	fmt.Println("Server starting on http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
