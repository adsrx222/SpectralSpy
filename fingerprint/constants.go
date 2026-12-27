package fingerprint

const SAMPLE_RATE = 44100
const WINDOW_SIZE = 4096
const HOP_SIZE = WINDOW_SIZE / 2

const PEAK_NEIGHBORHOOD_TIME = 5 // ±frames
const PEAK_NEIGHBORHOOD_FREQ = 5 // ±FFT bins

const TARGET_ZONE_TIME_START = 2 // frames ahead where zone begins
const TARGET_ZONE_TIME_END = 20  // frames ahead where zone ends
const TARGET_ZONE_FREQ_BINS = 5  // ±FFT bins around anchor frequency bin
const MAX_FAN_OUT = 10

const MAX_PEAKS_PER_FRAME = 5 // Top-K frame-level rate limit
const CFAR_TRAIN_BINS = 8     // CFAR noise estimation window size
const CFAR_GUARD_BINS = 2     // CFAR guard window size
const CFAR_FACTOR = 1.25      // SNR factor over dynamic noise floor
