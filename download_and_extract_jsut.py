import os
import sqlite3
import json
import csv
import subprocess
from datasets import load_dataset
from janome.tokenizer import Tokenizer
import soundfile as sf

# Setup directories
os.makedirs("data/tmp", exist_ok=True)
os.makedirs("data/audio/n5", exist_ok=True)
os.makedirs("data/audio/n4", exist_ok=True)
os.makedirs("data/audio/n3", exist_ok=True)
os.makedirs("data/audio/n2", exist_ok=True)
os.makedirs("data/audio/n1", exist_ok=True)
os.makedirs("data/metadata", exist_ok=True)

db_path = "jlpt_adapt.db"
conn = sqlite3.connect(db_path)
cursor = conn.cursor()

# 1. Load vocabulary word reference from SQLite to map levels
cursor.execute("SELECT jlpt_level, content FROM items WHERE domain = 'vocab'")
vocab_map = {}
for row in cursor.fetchall():
    level, content_str = row
    try:
        content = json.loads(content_str)
        question = content.get("question", "")
        if "「" in question and "」" in question:
            word = question.split("「")[1].split("」")[0]
            vocab_map[word] = level
    except Exception:
        continue

print(f"Loaded {len(vocab_map)} vocabulary words from database.")

# 2. Hugging Face CLI Download JSUT-basic5000 dataset
repo_id = "FluidInference/JSUT-basic5000"
local_dir = "data/tmp/jsut"

print(f"Downloading dataset '{repo_id}' via Hugging Face CLI...")
try:
    # Run huggingface-cli to download the files locally
    subprocess.run([
        "agent-adapt/.venv/bin/huggingface-cli", "download",
        repo_id,
        "--repo-type", "dataset",
        "--local-dir", local_dir
    ], check=True)
    print("Download completed successfully!")
except Exception as e:
    print(f"Hugging Face CLI download failed: {e}")
    exit(1)

# 3. Load downloaded Parquet files offline
print("Loading Parquet files from local disk...")
parquet_files = [
    os.path.join(local_dir, f) for f in os.listdir(local_dir) if f.endswith(".parquet")
]

if not parquet_files:
    print("No Parquet files found in the downloaded dataset folder.")
    exit(1)

try:
    # Load dataset completely offline from downloaded local Parquet files
    dataset = load_dataset("parquet", data_files=parquet_files, split="train")
    print(f"Loaded {len(dataset)} items from local Parquet files.")
except Exception as e:
    print(f"Failed to load dataset offline: {e}")
    exit(1)

# 4. Tokenize, Grade, and Save audio clips
tokenizer = Tokenizer()

def determine_jlpt_level(sentence):
    tokens = [t.surface for t in tokenizer.tokenize(sentence)]
    levels = []
    for token in tokens:
        if token in vocab_map:
            levels.append(vocab_map[token])
    
    if not levels:
        return "N5" # default fallback
    
    level_ranks = {"N5": 1, "N4": 2, "N3": 3, "N2": 4, "N1": 5}
    max_level = max(levels, key=lambda l: level_ranks.get(l, 1))
    return max_level

# Open level-specific TSV metadata files (tracked by Git)
level_files = {
    "N5": open("data/metadata/n5_audio.tsv", "w", encoding="utf-8", newline=""),
    "N4": open("data/metadata/n4_audio.tsv", "w", encoding="utf-8", newline=""),
    "N3": open("data/metadata/n3_audio.tsv", "w", encoding="utf-8", newline=""),
    "N2": open("data/metadata/n2_audio.tsv", "w", encoding="utf-8", newline=""),
    "N1": open("data/metadata/n1_audio.tsv", "w", encoding="utf-8", newline="")
}

writers = {}
headers = ["path", "sentence", "translation", "jlpt_level", "difficulty"]
for lvl, f in level_files.items():
    writers[lvl] = csv.writer(f, delimiter="\t")
    writers[lvl].writerow(headers)

# Clear existing pool before fresh import
cursor.execute("DELETE FROM audio_pool")

processed_count = 0
level_counts = {"N5": 0, "N4": 0, "N3": 0, "N2": 0, "N1": 0}

print("Grading sentences and extracting audio wav tracks...")
for item in dataset:
    # JSUT dataset schema uses "transcription" for text and "audio" for sound bytes
    sentence = item.get("transcription", "").strip()
    if not sentence:
        continue
        
    level = determine_jlpt_level(sentence)
    level_lower = level.lower()
    
    # Audio details
    audio_data = item["audio"]["array"]
    sample_rate = item["audio"]["sampling_rate"]
    
    filename = f"clip_{processed_count}.wav"
    relative_path = os.path.join("data", "audio", level_lower, filename)
    absolute_path = os.path.join("/home/shaur/agy-cli-projects/jlpt-sensai", relative_path)
    
    try:
        # Extract and write WAV file locally
        sf.write(absolute_path, audio_data, sample_rate)
        
        translation = "Spoken Japanese sentence"
        difficulty = 0.0
        
        # Write to Git-tracked metadata TSV
        writers[level].writerow([relative_path, sentence, translation, level, difficulty])
        
        # Seed SQLite audio_pool
        cursor.execute("""
            INSERT OR IGNORE INTO audio_pool (audio_filename, transcript, english_translation, jlpt_level, difficulty_b)
            VALUES (?, ?, ?, ?, ?)
        """, (relative_path, sentence, translation, level, difficulty))
        
        level_counts[level] += 1
        processed_count += 1
        
        if processed_count % 500 == 0:
            print(f"Processed {processed_count} clips...")
            
    except Exception as e:
        print(f"Error saving clip {filename}: {e}")

# Close all handles
for f in level_files.values():
    f.close()

conn.commit()
conn.close()

# Clean up Parquet temporary files to save space
print("Cleaning up temporary Parquet files...")
for f in parquet_files:
    try:
        os.remove(f)
    except Exception:
        pass
try:
    os.rmdir(local_dir)
except Exception:
    pass

print(f"Successfully processed, graded, and seeded {processed_count} speech clips!")
for lvl, cnt in level_counts.items():
    print(f"  - {lvl}: {cnt} clips")
print("Level-specific metadata files saved to data/metadata/ (tracked by Git).")
