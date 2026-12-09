package util

import (
	"golang.org/x/crypto/bcrypt"
)

// Le hachage du téléphone vit dans telephone.go.

func HashMotDePasse(motDePasse string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(motDePasse), bcrypt.DefaultCost)
	return string(hash), err
}

func VerifierMotDePasse(hash, motDePasse string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(motDePasse)) == nil
}
