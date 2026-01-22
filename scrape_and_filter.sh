#!/bin/bash

# Simple script to run Google Maps scraper with automatic filtering
# Usage: ./scrape_and_filter.sh "search query" [output_filename]

QUERY="$1"
OUTPUT_FILE="${2:-results.csv}"
TEMP_FILE="temp_$OUTPUT_FILE"

if [ -z "$QUERY" ]; then
    echo "Usage: $0 \"search query\" [output_filename]"
    echo "Example: $0 \"restaurants in New York\" ny_restaurants.csv"
    exit 1
fi

echo "Running Google Maps scraper for: $QUERY"

# Create temporary input file
echo "$QUERY" > temp_input.txt

# Run the scraper
./bin/google-maps-scraper -input temp_input.txt -results "$TEMP_FILE" -depth 1 -exit-on-inactivity 30s

if [ $? -eq 0 ] && [ -f "$TEMP_FILE" ]; then
    echo "Scraping completed. Filtering results..."
    
    # Filter the results to remove unwanted columns
    awk -F',' '
    BEGIN {
        OFS = ","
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
        for (i = 1; i <= NF; i++) {
            gsub(/^"|"$/, "", $i)
            if (!(tolower($i) in exclude)) {
                kept_cols[++col_count] = i
                printf "%s%s", (col_count > 1 ? OFS : ""), $i
            }
        }
        print ""
        next
    }
    {
        for (i = 1; i <= col_count; i++) {
            col_idx = kept_cols[i]
            printf "%s%s", (i > 1 ? OFS : ""), $col_idx
        }
        print ""
    }
    ' "$TEMP_FILE" > "$OUTPUT_FILE"
    
    echo "Filtered results saved to: $OUTPUT_FILE"
    echo "Columns kept: $(head -n 1 "$OUTPUT_FILE" | tr ',' '\n' | wc -l | xargs)"
    
    # Cleanup
    rm temp_input.txt "$TEMP_FILE"
else
    echo "Scraping failed or produced no results"
    rm -f temp_input.txt "$TEMP_FILE"
    exit 1
fi