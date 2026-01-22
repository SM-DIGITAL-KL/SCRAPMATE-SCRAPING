# AWS Lambda Deployment Guide

This guide explains how to deploy the Google Maps Scraper as an AWS Lambda function.

## Important Notes

⚠️ **The web UI cannot run on Lambda** - Lambda is designed for event-driven, short-lived functions. The web UI requires a long-running server, which is better suited for:
- Render.com
- Fly.io
- Railway
- EC2/ECS
- Self-hosted VPS

✅ **Lambda is perfect for**:
- Batch scraping jobs
- Scheduled scraping tasks
- API-triggered scraping
- Processing large keyword lists in parallel

## Prerequisites

1. AWS CLI installed and configured
2. Docker installed
3. AWS credentials with permissions:
   - Lambda (create/update functions)
   - ECR (push Docker images)
   - IAM (create roles)
   - S3 (upload results)

## Quick Deployment

### 1. Set AWS Credentials

```bash
export AWS_ACCESS_KEY_ID=AKIASY6OQMSMLTUQAOTS
export AWS_SECRET_ACCESS_KEY=YGAuzNnlkayiZj/QdJpHnzhaK2W53VwuwFGC/jn8
export AWS_REGION=ap-south-1
```

### 2. Configure Deployment

Edit `lambda-deploy.sh` and set:
- `FUNCTION_NAME`: Your Lambda function name
- `S3_BUCKET`: S3 bucket for storing results
- `MEMORY_SIZE`: Memory (max 3008 MB)
- `TIMEOUT`: Timeout in seconds (max 900 = 15 minutes)

### 3. Deploy

```bash
chmod +x lambda-deploy.sh
./lambda-deploy.sh
```

## Manual Deployment Steps

### Step 1: Build Docker Image

```bash
docker build -f Dockerfile.lambda -t google-maps-scraper-lambda .
```

### Step 2: Create ECR Repository

```bash
aws ecr create-repository \
    --repository-name google-maps-scraper \
    --region ap-south-1
```

### Step 3: Push to ECR

```bash
# Get login token
aws ecr get-login-password --region ap-south-1 | \
    docker login --username AWS --password-stdin \
    $(aws sts get-caller-identity --query Account --output text).dkr.ecr.ap-south-1.amazonaws.com

# Tag and push
ECR_URI=$(aws ecr describe-repositories --repository-names google-maps-scraper --region ap-south-1 --query 'repositories[0].repositoryUri' --output text)
docker tag google-maps-scraper-lambda:latest $ECR_URI:latest
docker push $ECR_URI:latest
```

### Step 4: Create IAM Role

```bash
# Create trust policy
cat > trust-policy.json <<EOF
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

# Create role
aws iam create-role \
    --role-name lambda-scraper-role \
    --assume-role-policy-document file://trust-policy.json

# Attach policies
aws iam attach-role-policy \
    --role-name lambda-scraper-role \
    --policy-arn arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole

aws iam attach-role-policy \
    --role-name lambda-scraper-role \
    --policy-arn arn:aws:iam::aws:policy/AmazonS3FullAccess

# Get role ARN
ROLE_ARN=$(aws iam get-role --role-name lambda-scraper-role --query 'Role.Arn' --output text)
```

### Step 5: Create Lambda Function

```bash
aws lambda create-function \
    --function-name google-maps-scraper \
    --package-type Image \
    --code ImageUri=$ECR_URI:latest \
    --role $ROLE_ARN \
    --memory-size 3008 \
    --timeout 900 \
    --ephemeral-storage Size=10240 \
    --region ap-south-1
```

## Invoking the Lambda

### Method 1: Direct Invocation

```bash
aws lambda invoke \
    --function-name google-maps-scraper \
    --payload '{
        "job_id": "test-job-001",
        "part": 0,
        "bucket_name": "your-s3-bucket",
        "keywords": ["restaurants in Mumbai"],
        "depth": 1,
        "concurrency": 1,
        "language": "en",
        "function_name": "google-maps-scraper",
        "disable_page_reuse": false,
        "extra_reviews": false
    }' \
    response.json \
    --region ap-south-1
```

### Method 2: Using the Invoker

The application includes an invoker mode that splits large keyword lists into chunks and invokes Lambda in parallel:

```bash
./google-maps-scraper \
    -aws-lambda-invoker \
    -function-name google-maps-scraper \
    -s3-bucket your-s3-bucket \
    -input queries.txt \
    -aws-region ap-south-1 \
    -aws-lambda-chunk-size 100
```

## Lambda Input Format

```json
{
  "job_id": "unique-job-id",
  "part": 0,
  "bucket_name": "s3-bucket-name",
  "keywords": ["keyword1", "keyword2"],
  "depth": 1,
  "concurrency": 1,
  "language": "en",
  "function_name": "google-maps-scraper",
  "disable_page_reuse": false,
  "extra_reviews": false
}
```

## Lambda Limitations

- **Max execution time**: 15 minutes (900 seconds)
- **Max memory**: 3008 MB
- **Max ephemeral storage**: 10 GB
- **Cold starts**: First invocation may take 30-60 seconds
- **Concurrent executions**: Limited by your AWS account limits

## Cost Optimization

1. **Use provisioned concurrency** for consistent performance (costs extra)
2. **Optimize memory** - More memory = faster CPU, but higher cost
3. **Use S3 for results** - Lambda /tmp is limited to 10GB
4. **Batch processing** - Process multiple keywords per invocation

## Monitoring

View logs in CloudWatch:

```bash
aws logs tail /aws/lambda/google-maps-scraper --follow --region ap-south-1
```

## Troubleshooting

### "Function not found"
- Check function name and region
- Verify IAM permissions

### "Out of memory"
- Increase memory allocation (up to 3008 MB)
- Reduce concurrency

### "Timeout"
- Increase timeout (up to 900 seconds)
- Reduce depth or number of keywords per invocation

### "Cold start too slow"
- Use provisioned concurrency
- Consider using ECS/Fargate for always-on workloads

## Updating Existing Function

The deployment script automatically:
- Checks if function exists
- Updates code without interfering with running invocations
- Preserves existing configuration

To update manually:

```bash
aws lambda update-function-code \
    --function-name google-maps-scraper \
    --image-uri $ECR_URI:latest \
    --region ap-south-1
```
