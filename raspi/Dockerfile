FROM python:3.12-slim-bookworm

WORKDIR /app

RUN apt-get update \
    && apt-get install -y --no-install-recommends libjpeg62-turbo zlib1g \
    && rm -rf /var/lib/apt/lists/*

COPY raspi/requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

COPY tools/preprocess_images.py .
COPY raspi/app.py raspi/options.py raspi/epub_cover.py raspi/epub_hold.py raspi/image_hold.py raspi/title_slug.py ./
COPY raspi/static ./static

EXPOSE 8765

CMD ["uvicorn", "app:app", "--host", "0.0.0.0", "--port", "8765"]