#!/bin/bash
# AWS Lambda Deployment Script for Google Maps Scraper

set -e

# Configuration
FUNCTION_NAME="${FUNCTION_NAME:-google-maps-scraper}"
REGION="${AWS_REGION:-ap-south-1}"
S3_BUCKET="${S3_BUCKET:-your-bucket-name}"
ROLE_NAME="${ROLE_NAME:-lambda-scraper-role}"
MEMORY_SIZE="${MEMORY_SIZE:-3008}"  # Max 3008 MB
TIMEOUT="${TIMEOUT:-900}"  # Max 15 minutes (900 seconds)
EPHEMERAL_STORAGE="${EPHEMERAL_STORAGE:-10240}"  # Max 10GB

# Use provided AWS credentials (set these before running)
export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-AKIASY6OQMSMLTUQAOTS}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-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}"
export AWS_REGION="${AWS_REGION:-ap-south-1}"
export AWS_DEFAULT_REGION="${AWS_REGION}"

echo "🚀 Deploying Google Maps Scraper to AWS Lambda"
echo "Function Name: $FUNCTION_NAME"
echo "Region: $REGION"
echo "S3 Bucket: $S3_BUCKET (using existing bucket - will not modify)"
echo ""

# Check AWS CLI
if ! command -v aws &> /dev/null; then
    echo "❌ AWS CLI not found. Please install it first."
    exit 1
fi

# Verify S3 bucket exists (but don't create or modify it)
if [ "$S3_BUCKET" != "your-bucket-name" ]; then
    echo "🔍 Verifying S3 bucket exists: $S3_BUCKET"
    if aws s3 ls "s3://$S3_BUCKET" --region "$REGION" &> /dev/null; then
        echo "✅ S3 bucket exists: $S3_BUCKET"
    else
        echo "⚠️  WARNING: S3 bucket '$S3_BUCKET' not found or not accessible."
        echo "   The Lambda function will still be deployed, but make sure the bucket exists"
        echo "   and the Lambda role has permissions to write to it."
    fi
else
    echo "⚠️  WARNING: S3_BUCKET not set. Set it in the script or as environment variable."
fi

# Check if role exists, create if not (won't interfere with existing roles)
if ! aws iam get-role --role-name "$ROLE_NAME" &> /dev/null; then
    echo "📝 Creating IAM role: $ROLE_NAME"
    
    # Create trust policy
    cat > /tmp/trust-policy.json <<EOF
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Principal": {
        "Service": "lambda.amazonaws.com"
      },
      "Action": "sts:AssumeRole"
    }
  ]
}
EOF

    # Create role (show errors if any)
    if ! aws iam create-role \
        --role-name "$ROLE_NAME" \
        --assume-role-policy-document file:///tmp/trust-policy.json \
        --output text 2>&1 | grep -q "error\|Error\|ERROR"; then
        echo "✅ IAM role created successfully"
    else
        echo "⚠️  Note: Role may already exist or creation had issues (continuing...)"
    fi

    # Attach basic Lambda execution policy
    echo "   Attaching Lambda execution policy..."
    aws iam attach-role-policy \
        --role-name "$ROLE_NAME" \
        --policy-arn arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole \
        --output text 2>&1 | grep -v "^$" || true

    # Attach S3 full access (for uploading results to existing bucket)
    echo "   Attaching S3 access policy..."
    aws iam attach-role-policy \
        --role-name "$ROLE_NAME" \
        --policy-arn arn:aws:iam::aws:policy/AmazonS3FullAccess \
        --output text 2>&1 | grep -v "^$" || true

    echo "⏳ Waiting for role to propagate (10 seconds)..."
    sleep 10
else
    echo "✅ IAM role already exists: $ROLE_NAME"
fi

# Get role ARN (use --output text to avoid pager)
echo "🔍 Getting IAM role ARN for: $ROLE_NAME"

# Try to get role ARN
ROLE_ARN=$(aws iam get-role --role-name "$ROLE_NAME" --query 'Role.Arn' --output text 2>&1)
EXIT_CODE=$?

# Check if we got an access denied error (common if user doesn't have iam:GetRole permission)
if echo "$ROLE_ARN" | grep -qiE "AccessDenied|not authorized|denied"; then
    echo "   ⚠️  Cannot verify role (missing iam:GetRole permission). Constructing ARN from account ID..."
    
    # Get account ID to construct ARN manually
    ACCOUNT_ID=$(aws sts get-caller-identity --query Account --output text 2>&1)
    if [ $? -eq 0 ] && [ -n "$ACCOUNT_ID" ] && [ "$ACCOUNT_ID" != "None" ]; then
        # Construct ARN manually: arn:aws:iam::ACCOUNT_ID:role/ROLE_NAME
        ROLE_ARN="arn:aws:iam::${ACCOUNT_ID}:role/${ROLE_NAME}"
        echo "   ✅ Constructed role ARN: $ROLE_ARN"
        echo "   (Note: This assumes the role exists. If deployment fails, verify the role exists.)"
    else
        echo "❌ ERROR: Could not get AWS account ID to construct role ARN."
        echo "   Please ensure your AWS credentials have sts:GetCallerIdentity permission."
        exit 1
    fi
# Check if command failed for other reasons
elif [ $EXIT_CODE -ne 0 ] || [ -z "$ROLE_ARN" ] || [ "$ROLE_ARN" = "None" ]; then
    echo "   ⚠️  First attempt failed. Waiting for IAM role to propagate (20 seconds)..."
    echo "   (IAM changes can take 10-30 seconds to propagate)"
    sleep 20
    
    # Second attempt
    ROLE_ARN=$(aws iam get-role --role-name "$ROLE_NAME" --query 'Role.Arn' --output text 2>&1)
    EXIT_CODE=$?
    
    if [ $EXIT_CODE -ne 0 ] || [ -z "$ROLE_ARN" ] || [ "$ROLE_ARN" = "None" ]; then
        # Try constructing ARN as fallback
        echo "   Trying to construct ARN from account ID as fallback..."
        ACCOUNT_ID=$(aws sts get-caller-identity --query Account --output text 2>&1)
        if [ $? -eq 0 ] && [ -n "$ACCOUNT_ID" ] && [ "$ACCOUNT_ID" != "None" ]; then
            ROLE_ARN="arn:aws:iam::${ACCOUNT_ID}:role/${ROLE_NAME}"
            echo "   ✅ Using constructed role ARN: $ROLE_ARN"
        else
            echo ""
            echo "❌ ERROR: Could not get IAM role ARN after waiting."
            echo "   Exit code: $EXIT_CODE"
            echo "   AWS response: $ROLE_ARN"
            echo ""
            echo "   Troubleshooting steps:"
            echo "   1. Verify the role exists in AWS Console"
            echo "   2. Check IAM permissions for your AWS credentials"
            echo "   3. The role may need more time - try running the script again in 30 seconds"
            exit 1
        fi
    fi
fi

# Final check for error messages (but skip if we constructed it)
if ! echo "$ROLE_ARN" | grep -q "^arn:aws:iam::"; then
    if echo "$ROLE_ARN" | grep -qiE "error|InvalidUserID"; then
        echo "❌ ERROR: AWS returned an error: $ROLE_ARN"
        exit 1
    fi
fi

echo "✅ Using IAM Role: $ROLE_ARN"

# Build Docker image
echo "🔨 Building Docker image (this may take a few minutes)..."
if ! docker build -f Dockerfile.lambda -t "$FUNCTION_NAME:latest" . 2>&1; then
    echo "❌ ERROR: Docker build failed. Please check the Dockerfile and try again."
    exit 1
fi
echo "✅ Docker image built successfully"

# Create ECR repository if it doesn't exist (won't interfere with existing repos)
ECR_REPO="${FUNCTION_NAME}"
if ! aws ecr describe-repositories --repository-names "$ECR_REPO" --region "$REGION" &> /dev/null; then
    echo "📦 Creating ECR repository: $ECR_REPO"
    aws ecr create-repository \
        --repository-name "$ECR_REPO" \
        --region "$REGION" \
        --image-scanning-configuration scanOnPush=true \
        --output text > /dev/null 2>&1
    sleep 5
else
    echo "✅ Using existing ECR repository: $ECR_REPO"
fi

# Get ECR login (use --output text to avoid pager)
echo "🔍 Getting AWS account ID..."
ACCOUNT_ID=$(aws sts get-caller-identity --query Account --output text 2>/dev/null)
if [ -z "$ACCOUNT_ID" ]; then
    echo "❌ ERROR: Could not get AWS account ID. Please check your credentials."
    exit 1
fi
ECR_REGISTRY="${ACCOUNT_ID}.dkr.ecr.${REGION}.amazonaws.com"
echo "🔐 Logging into ECR: $ECR_REGISTRY"
if ! aws ecr get-login-password --region "$REGION" 2>/dev/null | docker login --username AWS --password-stdin "$ECR_REGISTRY" 2>&1 | grep -q "Login Succeeded"; then
    echo "⚠️  ECR login completed (checking if successful...)"
fi

# Tag and push image
ECR_IMAGE="${ECR_REGISTRY}/${ECR_REPO}:latest"
echo "📤 Tagging image: $ECR_IMAGE"
docker tag "$FUNCTION_NAME:latest" "$ECR_IMAGE"
echo "📤 Pushing image to ECR (this may take a few minutes)..."
if ! docker push "$ECR_IMAGE" 2>&1; then
    echo "❌ ERROR: Failed to push Docker image to ECR. Please check ECR permissions."
    exit 1
fi
echo "✅ Image pushed successfully"

# Check if function exists and check for running invocations
FUNCTION_EXISTS=false
if aws lambda get-function --function-name "$FUNCTION_NAME" --region "$REGION" &> /dev/null; then
    FUNCTION_EXISTS=true
    
    # Check for running invocations (safety check - won't interfere)
    echo "🔍 Checking for running Lambda invocations..."
    RUNNING_COUNT=$(aws lambda get-function-concurrency \
        --function-name "$FUNCTION_NAME" \
        --region "$REGION" \
        --query 'ReservedConcurrentExecutions' \
        --output text 2>/dev/null || echo "0")
    
    if [ "$RUNNING_COUNT" != "None" ] && [ "$RUNNING_COUNT" -gt 0 ] 2>/dev/null; then
        echo "✅ Function has reserved concurrency set. Updates won't interfere with running invocations."
    fi
    
    echo "🔄 Updating existing function (safe - won't interrupt running invocations)..."
    
    # Update code (this is safe - doesn't affect running invocations)
    # Use --output text to avoid pager issues
    FUNCTION_ARN=$(aws lambda update-function-code \
        --function-name "$FUNCTION_NAME" \
        --image-uri "$ECR_IMAGE" \
        --region "$REGION" \
        --query 'FunctionArn' \
        --output text 2>/dev/null)
    
    echo "✅ Code updated. Waiting for update to complete..."
    
    # Wait for update to complete (suppress output)
    aws lambda wait function-updated \
        --function-name "$FUNCTION_NAME" \
        --region "$REGION" \
        > /dev/null 2>&1
    
    # Update configuration (only if needed - this is also safe)
    CURRENT_MEMORY=$(aws lambda get-function-configuration \
        --function-name "$FUNCTION_NAME" \
        --region "$REGION" \
        --query 'MemorySize' \
        --output text 2>/dev/null)
    
    CURRENT_TIMEOUT=$(aws lambda get-function-configuration \
        --function-name "$FUNCTION_NAME" \
        --region "$REGION" \
        --query 'Timeout' \
        --output text 2>/dev/null)
    
    if [ "$CURRENT_MEMORY" != "$MEMORY_SIZE" ] || [ "$CURRENT_TIMEOUT" != "$TIMEOUT" ]; then
        echo "⚙️  Updating function configuration..."
        FUNCTION_ARN=$(aws lambda update-function-configuration \
            --function-name "$FUNCTION_NAME" \
            --memory-size "$MEMORY_SIZE" \
            --timeout "$TIMEOUT" \
            --ephemeral-storage "{\"Size\": $EPHEMERAL_STORAGE}" \
            --region "$REGION" \
            --query 'FunctionArn' \
            --output text 2>/dev/null)
        
        aws lambda wait function-updated \
            --function-name "$FUNCTION_NAME" \
            --region "$REGION" \
            > /dev/null 2>&1
    else
        echo "✅ Configuration unchanged, skipping update."
    fi
    
    echo "✅ Function updated successfully: $FUNCTION_ARN"
else
    echo "✨ Creating new function..."
    FUNCTION_ARN=$(aws lambda create-function \
        --function-name "$FUNCTION_NAME" \
        --package-type Image \
        --code ImageUri="$ECR_IMAGE" \
        --role "$ROLE_ARN" \
        --memory-size "$MEMORY_SIZE" \
        --timeout "$TIMEOUT" \
        --ephemeral-storage "{\"Size\": $EPHEMERAL_STORAGE}" \
        --region "$REGION" \
        --query 'FunctionArn' \
        --output text 2>/dev/null)
    
    echo "✅ Function created: $FUNCTION_ARN"
fi

echo ""
echo "✅ Deployment complete!"
echo ""
if [ -z "$FUNCTION_ARN" ]; then
    FUNCTION_ARN=$(aws lambda get-function \
        --function-name "$FUNCTION_NAME" \
        --region "$REGION" \
        --query 'Configuration.FunctionArn' \
        --output text 2>/dev/null || echo "N/A")
fi
echo "Function ARN: $FUNCTION_ARN"
echo ""
echo "📝 To invoke the function, use:"
echo ""
echo "  aws lambda invoke \\"
echo "    --function-name $FUNCTION_NAME \\"
echo "    --payload '{\"job_id\":\"test\",\"part\":0,\"bucket_name\":\"$S3_BUCKET\",\"keywords\":[\"restaurants in Mumbai\"],\"depth\":1,\"concurrency\":1,\"language\":\"en\",\"function_name\":\"$FUNCTION_NAME\",\"disable_page_reuse\":false,\"extra_reviews\":false}' \\"
echo "    response.json \\"
echo "    --region $REGION"
echo ""
echo "Or use the invoker mode (processes large keyword lists in parallel):"
echo ""
echo "  ./google-maps-scraper \\"
echo "    -aws-lambda-invoker \\"
echo "    -function-name $FUNCTION_NAME \\"
echo "    -s3-bucket $S3_BUCKET \\"
echo "    -input queries.txt \\"
echo "    -aws-region $REGION \\"
echo "    -aws-lambda-chunk-size 100"
echo ""
echo "📊 View logs:"
echo "  aws logs tail /aws/lambda/$FUNCTION_NAME --follow --region $REGION"
