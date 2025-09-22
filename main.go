package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

/////////////////////////////////////////////////
// DB Model
/////////////////////////////////////////////////

type User struct {
	ID        uint   `gorm:"primaryKey"`
	UID       string `gorm:"uniqueIndex;size:128"`
	CN        string
	Mail      string
	DN        string
	CreatedAt time.Time
	UpdatedAt time.Time
}

/////////////////////////////////////////////////
// Fake LDAP data (mock)
/////////////////////////////////////////////////

var fakeLDAPUsers = []User{
	{UID: "jdoe", CN: "John Doe", Mail: "jdoe@example.org", DN: "uid=jdoe,ou=People,dc=example,dc=org"},
	{UID: "asmith", CN: "Alice Smith", Mail: "asmith@example.org", DN: "uid=asmith,ou=People,dc=example,dc=org"},
}

var fakePasswords = map[string]string{
	"jdoe":   "password123",
	"asmith": "secret",
}

/////////////////////////////////////////////////
// DB Init
/////////////////////////////////////////////////

func initDB(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	if err := db.AutoMigrate(&User{}); err != nil {
		return nil, err
	}
	return db, nil
}

/////////////////////////////////////////////////
// Mock LDAP functions
/////////////////////////////////////////////////

func ldapSearchUsers() []User {
	return fakeLDAPUsers
}

func ldapAuthenticate(username, password string) (*User, bool) {
	expected, ok := fakePasswords[username]
	if !ok || password != expected {
		return nil, false
	}
	for _, u := range fakeLDAPUsers {
		if u.UID == username {
			return &u, true
		}
	}
	return nil, false
}

/////////////////////////////////////////////////
// Sync to DB
/////////////////////////////////////////////////

func syncUsersToDB(db *gorm.DB, users []User) (int, error) {
	count := 0
	for _, u := range users {
		res := db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "uid"}},
			UpdateAll: true,
		}).Create(&u)
		if res.Error != nil {
			return count, res.Error
		}
		count++
	}
	return count, nil
}

/////////////////////////////////////////////////
// HTTP Handlers
/////////////////////////////////////////////////

type loginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func makeHandlers(db *gorm.DB) {
	http.HandleFunc("/sync", func(w http.ResponseWriter, r *http.Request) {
		users := ldapSearchUsers()
		n, err := syncUsersToDB(db, users)
		if err != nil {
			http.Error(w, "db error: "+err.Error(), http.StatusInternalServerError)
			return
		}
		fmt.Fprintf(w, "synced %d users\n", n)
	})

	http.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "use POST", http.StatusMethodNotAllowed)
			return
		}
		var req loginReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		u, ok := ldapAuthenticate(req.Username, req.Password)
		if !ok {
			http.Error(w, "invalid credentials", http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"uid":  u.UID,
			"cn":   u.CN,
			"mail": u.Mail,
			"dn":   u.DN,
		})
	})
}

/////////////////////////////////////////////////
// Main
/////////////////////////////////////////////////

func main() {
	// Load .env file if exists
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using environment variables")
	}

	// Get DSN from env
	dsn := os.Getenv("DATABASE_DSN")
	if dsn == "" {
		log.Fatal("Please set DATABASE_DSN environment variable")
	}

	db, err := initDB(dsn)
	if err != nil {
		log.Fatalf("DB init error: %v", err)
	}

	makeHandlers(db)
	fmt.Println("DSN:", dsn)

	log.Println("Server listening on :8080")
	if err := http.ListenAndServe(":8080", nil); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
