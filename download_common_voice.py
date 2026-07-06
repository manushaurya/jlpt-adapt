import os
import subprocess

# Ensure target directories exist
os.makedirs("data/tmp", exist_ok=True)
os.makedirs("data/common_voice", exist_ok=True)

dataset_url = "https://mozilladatacollective.com/datasets/cmqim4lxy00tunr07cjkcupeg"
zip_path = "data/tmp/common_voice_ja.zip"

print(f"Downloading Mozilla Common Voice Japanese dataset from: {dataset_url}")
print("This may take some time depending on your connection speed...")

try:
    # 1. Download dataset using curl
    subprocess.run([
        "curl", "-L", "-A", "Mozilla/5.0",
        "-o", zip_path,
        dataset_url
    ], check=True)
    print("Download completed successfully!")
    
    # 2. Extract dataset
    print("Extracting dataset to data/common_voice/...")
    # Using python built-in zipfile or standard unzip if available
    try:
        import zipfile
        with zipfile.ZipFile(zip_path, 'r') as zip_ref:
            zip_ref.extractall("data/common_voice")
        print("Extraction completed successfully!")
    except Exception as zip_err:
        print(f"Python extraction failed ({zip_err}), attempting system unzip...")
        subprocess.run(["unzip", "-q", zip_path, "-d", "data/common_voice"], check=True)
        print("System extraction completed successfully!")
        
    # 3. Clean up archive to save space
    print("Cleaning up temporary download archive...")
    os.remove(zip_path)
    print("Finished download and setup!")
    
except Exception as e:
    print(f"An error occurred during download/extraction: {e}")
    if os.path.exists(zip_path):
        os.remove(zip_path)
    exit(1)
