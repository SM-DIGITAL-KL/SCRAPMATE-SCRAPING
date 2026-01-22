#!/bin/bash

# Script to filter Google Maps scraper results
# Removes unwanted columns: input_id, link, category, open_hours, plus_code, 
# reviews_per_rating, review_count, review_rating, cid

INPUT_FILE="$1"
OUTPUT_FILE="$2"

if [ $# -ne 2 ]; then
    echo "Usage: $0 <input_csv_file> <output_csv_file>"
    echo "Example: $0 results.csv filtered_results.csv"
    exit 1
fi

if [ ! -f "$INPUT_FILE" ]; then
    echo "Error: Input file '$INPUT_FILE' not found"
    exit 1
fi

# Get header line
HEADER=$(head -n 1 "$INPUT_FILE")

# Define columns to keep (excluding the unwanted ones)
# We'll keep: title, address, website, phone, latitude, longitude, status, 
# descriptions, reviews_link, thumbnail, timezone, price_range, data_id, place_id,
# images, reservations, order_online, menu, owner, complete_address, about, 
# user_reviews, user_reviews_extended, emails

# Process the file - keep header and filter columns
awk -F',' '
BEGIN {
    OFS = ","
    # Columns to exclude by name
    exclude["input_id"] = 1
    exclude["link"] = 1
    exclude["category"] = 1
    exclude["open_hours"] = 1
    exclude["plus_code"] = 1
    exclude["reviews_per_rating"] = 1
    exclude["review_count"] = 1
    exclude["review_rating"] = 1
    exclude["cid"] = 1
}
NR == 1 {
    # Process header
    for (i = 1; i <= NF; i++) {
        gsub(/^"|"$/, "", $i)  # Remove quotes
        if (!(tolower($i) in exclude)) {
            kept_cols[++col_count] = i
            printf "%s%s", (col_count > 1 ? OFS : ""), $i
        }
    }
    print ""
    next
}
{
    # Process data rows
    for (i = 1; i <= col_count; i++) {
        col_idx = kept_cols[i]
        printf "%s%s", (i > 1 ? OFS : ""), $col_idx
    }
    print ""
}
' "$INPUT_FILE" > "$OUTPUT_FILE"

echo "Filtered results saved to: $OUTPUT_FILE"
echo "Original columns: $(head -n 1 "$INPUT_FILE" | tr ',' '\n' | wc -l | xargs)"
echo "Filtered columns: $(head -n 1 "$OUTPUT_FILE" | tr ',' '\n' | wc -l | xargs)"