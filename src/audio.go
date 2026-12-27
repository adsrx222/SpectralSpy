package SpectralSpy

import (
	"crypto/sha1"
	"encoding/hex"

	"github.com/adsrx222/SpectralSpy/internal/audiofile"
)

func processWAV(path string) ([]float64, error) {
	return audiofile.ReadWAV(path, 44100, true)
}

func getSongID(wavPath string) string {
	hashArray := sha1.Sum([]byte(wavPath))
	return hex.EncodeToString(hashArray[:])
}
