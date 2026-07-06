import os
import sqlite3
import json
import csv
from huggingface_hub import hf_hub_download
from janome.tokenizer import Tokenizer

# Setup directories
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

# 2. Download transcript file from HF
repo_id = "FluidInference/JSUT-basic5000"
print("Downloading transcript file from Hugging Face Hub...")
try:
    transcript_path = hf_hub_download(
        repo_id=repo_id,
        filename="basic5000/transcript_utf8.txt",
        repo_type="dataset"
    )
    print("Transcript downloaded successfully!")
except Exception as e:
    print(f"Failed to download transcripts: {e}")
    exit(1)

# 3. Tokenize, Grade, and Filter target level clips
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

# Parse transcript file
all_candidates = []
with open(transcript_path, "r", encoding="utf-8") as f:
    for line in f:
        line = line.strip()
        if not line or ":" not in line:
            continue
        clip_id, sentence = line.split(":", 1)
        level = determine_jlpt_level(sentence)
        all_candidates.append({
            "clip_id": clip_id,
            "sentence": sentence,
            "level": level
        })

print(f"Analyzed and graded {len(all_candidates)} candidates.")

# Filter: Pick targets to download (e.g. 25 clips per level to keep it super lightweight but comprehensive)
level_targets = {"N5": [], "N4": [], "N3": [], "N2": [], "N1": []}
for cand in all_candidates:
    lvl = cand["level"]
    if len(level_targets[lvl]) < 25:
        level_targets[lvl].append(cand)

# Clear existing pool before fresh import
cursor.execute("DELETE FROM audio_pool")

# Open level-specific TSV metadata files (tracked by Git)
level_files = {}
writers = {}
headers = ["path", "sentence", "translation", "jlpt_level", "difficulty"]

for lvl in level_targets.keys():
    level_files[lvl] = open(f"data/metadata/{lvl.lower()}_audio.tsv", "w", encoding="utf-8", newline="")
    writers[lvl] = csv.writer(level_files[lvl], delimiter="\t")
    writers[lvl].writerow(headers)

processed_count = 0

print("Downloading selected WAV files and seeding database...")
for lvl, items in level_targets.items():
    for item in items:
        clip_id = item["clip_id"]
        sentence = item["sentence"]
        
        # Suffix matching HF repo file structure
        filename = f"basic5000/wav/{clip_id}.wav"
        
        # Target local save paths
        relative_path = os.path.join("data", "audio", lvl.lower(), f"{clip_id}.wav")
        absolute_path = os.path.join("/home/shaur/agy-cli-projects/jlpt-sensai", relative_path)
        
        try:
            # Download file from HF
            downloaded_tmp_path = hf_hub_download(
                repo_id=repo_id,
                filename=filename,
                repo_type="dataset"
            )
            
            # Copy to local directory
            import shutil
            shutil.copy(downloaded_tmp_path, absolute_path)
            
            translation = "Spoken Japanese sentence"
            difficulty = 0.0
            
            # Write to Git-tracked metadata TSV
            writers[lvl].writerow([relative_path, sentence, translation, lvl, difficulty])
            
            # Seed SQLite audio_pool
            cursor.execute("""
                INSERT OR IGNORE INTO audio_pool (audio_filename, transcript, english_translation, jlpt_level, difficulty_b)
                VALUES (?, ?, ?, ?, ?)
            """, (relative_path, sentence, translation, lvl, difficulty))
            
            processed_count += 1
            if processed_count % 10 == 0:
                print(f"Downloaded and processed {processed_count} clips...")
                
        except Exception as e:
            print(f"Error processing {clip_id}: {e}")

# Close file handles
for f in level_files.values():
    f.close()

conn.commit()
conn.close()

print(f"Successfully downloaded, graded, and seeded {processed_count} speech clips!")
for lvl, items in level_targets.items():
    print(f"  - {lvl}: {len(items)} clips")
print("Level-specific metadata files saved to data/metadata/ (tracked by Git).")
