import os
import sqlite3
import hashlib
import subprocess
import json

# Setup local storage folders
os.makedirs("data/audio/n5", exist_ok=True)
os.makedirs("data/audio/n4", exist_ok=True)
os.makedirs("data/audio/n3", exist_ok=True)
os.makedirs("data/audio/n2", exist_ok=True)

db_path = "jlpt_adapt.db"
conn = sqlite3.connect(db_path)
cursor = conn.cursor()

# Query vocab database to match levels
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

# High-quality target files from Wikimedia Commons
target_words = [
    # N5 Words
    {"word": "食べる", "transcript": "たべる", "name": "Ja-taberu.ogg", "level": "N5"},
    {"word": "飲む", "transcript": "のむ", "name": "Ja-nomu.ogg", "level": "N5"},
    {"word": "行く", "transcript": "いく", "name": "Ja-iku.ogg", "level": "N5"},
    {"word": "先生", "transcript": "せんせい", "name": "Ja-sensei.ogg", "level": "N5"},
    {"word": "水", "transcript": "みず", "name": "Ja-mizu.ogg", "level": "N5"},
    {"word": "友達", "transcript": "ともだち", "name": "Ja-tomodachi.ogg", "level": "N5"},
    {"word": "猫", "transcript": "ねこ", "name": "Ja-neko.ogg", "level": "N5"},
    {"word": "犬", "transcript": "いぬ", "name": "Ja-inu.ogg", "level": "N5"},
    {"word": "本", "transcript": "ほん", "name": "Ja-hon.ogg", "level": "N5"},
    {"word": "車", "transcript": "くるま", "name": "Ja-kuruma.ogg", "level": "N5"},
    
    # N4 Words
    {"word": "起きる", "transcript": "おきる", "name": "Ja-okiru.ogg", "level": "N4"},
    {"word": "歌う", "transcript": "うたう", "name": "Ja-utau.ogg", "level": "N4"},
    {"word": "走る", "transcript": "はしる", "name": "Ja-hashiru.ogg", "level": "N4"},
    {"word": "新聞", "transcript": "しんぶん", "name": "Ja-shinbun.ogg", "level": "N4"},
    {"word": "食堂", "transcript": "しょくどう", "name": "Ja-shokudo.ogg", "level": "N4"},
    
    # N3 Words
    {"word": "運転", "transcript": "うんてん", "name": "Ja-unten.ogg", "level": "N3"},
    {"word": "計画", "transcript": "けいかく", "name": "Ja-keikaku.ogg", "level": "N3"},
    {"word": "歴史", "transcript": "れきし", "name": "Ja-rekishi.ogg", "level": "N3"},
    {"word": "複雑", "transcript": "ふくざつ", "name": "Ja-fukuzatsu.ogg", "level": "N3"},
    
    # N2 Words
    {"word": "貿易", "transcript": "ぼうえき", "name": "Ja-boeki.ogg", "level": "N2"},
    {"word": "輸出", "transcript": "ゆしゅつ", "name": "Ja-yushutsu.ogg", "level": "N2"},
    {"word": "輸入", "transcript": "ゆにゅう", "name": "Ja-yunyu.ogg", "level": "N2"},
    {"word": "結構", "transcript": "けっこう", "name": "Ja-kekko.ogg", "level": "N2"}
]

def get_wikimedia_url(filename):
    filename = filename.replace(" ", "_")
    md5 = hashlib.md5(filename.encode('utf-8')).hexdigest()
    return f"https://upload.wikimedia.org/wikipedia/commons/{md5[0]}/{md5[:2]}/{filename}"

success_count = 0

for item in target_words:
    # Build candidate names: hiragana and romaji, ogg and oga
    romaji_base = item["name"].replace(".ogg", "")
    candidates = [
        f"Ja-{item['transcript']}.ogg",
        f"Ja-{item['transcript']}.oga",
        f"{romaji_base}.ogg",
        f"{romaji_base}.oga"
    ]
    
    downloaded = False
    for cand in candidates:
        url = get_wikimedia_url(cand)
        local_dir = os.path.join("data/audio", item["level"].lower())
        local_path = os.path.join(local_dir, cand)
        
        print(f"Downloading candidate {cand}...")
        try:
            # Download directly
            subprocess.run(
                ["curl", "-sL", "-A", "Mozilla/5.0", "-o", local_path, url],
                check=True
            )
            
            # Check if file is small (which means 404 or 429 HTML block error page)
            if os.path.exists(local_path) and os.path.getsize(local_path) > 500:
                print(f"Success! Saved {cand} ({os.path.getsize(local_path)} bytes)")
                
                # Check DB mapping for the word's level
                word_level = vocab_map.get(item["word"], item["level"])
                db_filepath = os.path.join("data/audio", item["level"].lower(), cand)
                
                cursor.execute("""
                    INSERT OR IGNORE INTO audio_pool (audio_filename, transcript, english_translation, jlpt_level, difficulty_b)
                    VALUES (?, ?, ?, ?, ?)
                """, (db_filepath, item["word"], f"Pronunciation of the word '{item['word']}'", word_level, 0.0))
                
                success_count += 1
                downloaded = True
                break
            else:
                if os.path.exists(local_path):
                    os.remove(local_path)
        except Exception as e:
            print(f"Failed to download candidate {cand}: {e}")
            if os.path.exists(local_path):
                os.remove(local_path)
            
    if not downloaded:
        print(f"Could not find valid file for {item['word']}")

conn.commit()
conn.close()
print(f"Successfully processed, graded, and seeded {success_count} speech clips into your SQLite audio pool!")
