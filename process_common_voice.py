import os
import sqlite3
import json
import csv
from janome.tokenizer import Tokenizer

# Setup folders
os.makedirs("data/metadata", exist_ok=True)

db_path = "jlpt_adapt.db"
conn = sqlite3.connect(db_path)
cursor = conn.cursor()

# 1. Load word reference map from database to match JLPT levels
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

# 2. Tokenizer setup
tokenizer = Tokenizer()

def determine_jlpt_level(sentence):
    tokens = [t.surface for t in tokenizer.tokenize(sentence)]
    levels = []
    for token in tokens:
        if token in vocab_map:
            levels.append(vocab_map[token])
    
    if not levels:
        return "N5" # default fallback
    
    # Sentence level is the highest level vocabulary word in it
    level_ranks = {"N5": 1, "N4": 2, "N3": 3, "N2": 4, "N1": 5}
    max_level = max(levels, key=lambda l: level_ranks.get(l, 1))
    return max_level

# 3. Process local Common Voice validated.tsv metadata
# Standard paths for Common Voice datasets extracted locally
common_voice_dir = "data/common_voice"
validated_tsv_path = os.path.join(common_voice_dir, "validated.tsv")

if not os.path.exists(validated_tsv_path):
    # Fallback to look inside subdirectories
    found = False
    for root, dirs, files in os.walk(common_voice_dir):
        if "validated.tsv" in files:
            validated_tsv_path = os.path.join(root, "validated.tsv")
            common_voice_dir = root
            found = True
            break
    if not found:
        print(f"validated.tsv not found in {common_voice_dir}.")
        print("Please download and extract the Mozilla Common Voice Japanese dataset to 'data/common_voice/' first.")
        exit(1)

print(f"Found dataset validated.tsv at: {validated_tsv_path}")

# Initialize metadata writers for each level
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

total_processed = 0
level_counts = {"N5": 0, "N4": 0, "N3": 0, "N2": 0, "N1": 0}

print("Parsing transcripts and grading clips...")
with open(validated_tsv_path, "r", encoding="utf-8") as tsv_file:
    reader = csv.DictReader(tsv_file, delimiter="\t")
    for row in reader:
        sentence = row.get("sentence", "").strip()
        path = row.get("path", "").strip()
        if not sentence or not path:
            continue
            
        level = determine_jlpt_level(sentence)
        
        # English translation (Mozilla Common Voice does not have translation, so we place placeholder)
        translation = "Spoken Japanese sentence"
        difficulty = 0.0
        
        # Write to our Git-tracked metadata file
        # Relative file path inside local common voice structure
        local_audio_path = os.path.join("data/common_voice/clips", path)
        
        writers[level].writerow([local_audio_path, sentence, translation, level, difficulty])
        
        # Seed local SQLite audio_pool
        cursor.execute("""
            INSERT OR IGNORE INTO audio_pool (audio_filename, transcript, english_translation, jlpt_level, difficulty_b)
            VALUES (?, ?, ?, ?, ?)
        """, (local_audio_path, sentence, translation, level, difficulty))
        
        level_counts[level] += 1
        total_processed += 1
        
        if total_processed % 5000 == 0:
            print(f"Processed {total_processed} items...")

# Clean up files
for f in level_files.values():
    f.close()

conn.commit()
conn.close()

print(f"Finished preprocessing Common Voice Japanese!")
print(f"Total processed: {total_processed}")
for lvl, cnt in level_counts.items():
    print(f"  - {lvl}: {cnt} clips")
print("Level-specific metadata files saved to data/metadata/ (tracked by Git).")
