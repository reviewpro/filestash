#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <gif_lib.h>
#include <webp/encode.h>
#include <unistd.h>
#include "utils.h"
#include "image_gif_vendor.h"

// Largest logical screen, and first frame, in pixels, the thumbnailer decodes: 25 million
// pixels is a 100 MB RGBA canvas, next to a raster of up to 25 MB for the frame. The thumbnail
// buffer stays small, as both its sides are at most the target size. Larger screens and
// frames are refused rather than allocated.
#define GIF_MAX_PIXELS ((size_t)25000000)

int DGifSlurp2(GifFileType *GifFile);
int DGifCloseFile2(GifFileType *GifFile, int *ErrorCode);

int gif_to_webp(int inputDesc, int outputDesc, int targetSize) {
#ifdef HAS_DEBUG
  clock_t t;
  t = clock();
#endif
  int status = 0;
  int error;
  if (targetSize < 0) targetSize = -targetSize;

  // STEP1: setup gif
  GifFileType* gif;
  uint8_t* gif_rgba;
  uint8_t* scaled_rgba;
  if((gif = DGifOpenFileHandle(inputDesc, &error)) == NULL) {
    status = 1;
    goto CLEANUP_AND_ABORT;
  }
  DEBUG("after gif opened");
  int width = gif->SWidth;
  int height = gif->SHeight;
  // The logical screen size comes from the file and is attacker controlled: refuse an empty
  // screen, and one so large that the RGBA canvas would exhaust memory or overflow width*height*4.
  // It is checked before decoding, as DGifSlurp2 already allocates the first frame.
  if (width <= 0 || height <= 0 || (size_t)width * (size_t)height > GIF_MAX_PIXELS) {
    status = 1;
    goto CLEANUP_AND_ABORT_A;
  }
  if (DGifSlurp2(gif) != GIF_OK) {
    status = 1;
    goto CLEANUP_AND_ABORT_A;
  }
  // Scale on the longer side, rounded up, so both sides of the thumbnail fit in targetSize:
  // scaling on the width alone left a tall narrow screen (300x65535) at full size, and the
  // scaled buffer then doubled the memory of the canvas.
  int longest = (width > height) ? width : height;
  int scale_factor = (targetSize > 0 && longest > targetSize) ? (longest + targetSize - 1) / targetSize : 1;
  int thumb_width = width / scale_factor;
  int thumb_height = height / scale_factor;
  if (thumb_width < 1) thumb_width = 1;
  if (thumb_height < 1) thumb_height = 1;
  DEBUG("after gif ready");

  // STEP2: convert frame to RGBA
  if (gif->ImageCount == 0) {
	status = 1;
    goto CLEANUP_AND_ABORT_A;
  }
  SavedImage* firstFrame = &gif->SavedImages[0];
  ColorMapObject* colorMap = (firstFrame->ImageDesc.ColorMap) ? firstFrame->ImageDesc.ColorMap : gif->SColorMap;
  GifByteType* gifBytes = firstFrame->RasterBits;
  if (colorMap == NULL || colorMap->Colors == NULL || gifBytes == NULL) {
    status = 1;
    goto CLEANUP_AND_ABORT_A;
  } else if (!(gif_rgba = (uint8_t*)calloc((size_t)width * (size_t)height, 4))) {
    status = 1;
    goto CLEANUP_AND_ABORT_A;
  }
  // The raster of the first frame holds frame_width x frame_height pixels placed at
  // (frame_left, frame_top) on the screen, and is usually smaller than the screen. Copy only
  // the part of the frame that lies on the screen; the rest of the canvas stays transparent.
  // A colour index outside the colour map is drawn transparent instead of read past the map.
  int frame_left = firstFrame->ImageDesc.Left;
  int frame_top = firstFrame->ImageDesc.Top;
  int frame_width = firstFrame->ImageDesc.Width;
  int frame_height = firstFrame->ImageDesc.Height;
  GifColorType* colorMapEntry;
  for (int fy = 0; fy < frame_height; ++fy) {
    int y = frame_top + fy;
    if (y < 0 || y >= height) continue;
    for (int fx = 0; fx < frame_width; ++fx) {
      int x = frame_left + fx;
      if (x < 0 || x >= width) continue;
      int colorIndex = gifBytes[(size_t)fy * frame_width + fx];
      if (colorIndex >= colorMap->ColorCount) continue;
      colorMapEntry = &colorMap->Colors[colorIndex];
      size_t i = ((size_t)y * width + x) * 4;
      gif_rgba[i + 0] = colorMapEntry->Red;
      gif_rgba[i + 1] = colorMapEntry->Green;
      gif_rgba[i + 2] = colorMapEntry->Blue;
      gif_rgba[i + 3] = 0xFF;
    }
  }
  DEBUG("after gif rgba convert");

  // STEP3: scale the image
  if (!(scaled_rgba = (uint8_t*)malloc(thumb_width * thumb_height * 4))) {
    free(gif_rgba);
    status = 1;
    goto CLEANUP_AND_ABORT_A;
  }
  int x, y, srcIndex, destIndex;
  for (int i = 0; i < thumb_height; ++i) {
    for (int j = 0; j < thumb_width; ++j) {
      x = j * width / thumb_width;
      y = i * height / thumb_height;
      srcIndex = (y * width + x) * 4;
      destIndex = (i * thumb_width + j) * 4;
      memcpy(&scaled_rgba[destIndex], &gif_rgba[srcIndex], 4);
    }
  }
  free(gif_rgba);
  DEBUG("after image scaled");

  // STEP4: write image as webp
  uint8_t* webp_output_data;
  size_t webp_output_size = WebPEncodeRGBA(scaled_rgba, thumb_width, thumb_height, thumb_width * 4, 75, &webp_output_data);
  free(scaled_rgba);
  if (webp_output_size == 0) {
    status = 1;
    goto CLEANUP_AND_ABORT_A;
  }
  if (write(outputDesc, webp_output_data, webp_output_size) != webp_output_size) {
    status = 1;
    ERROR("unexpected number of bytes written");
  }
  WebPFree(webp_output_data);
  DEBUG("after webp written");

 CLEANUP_AND_ABORT_A:
  DGifCloseFile2(gif, &error);

 CLEANUP_AND_ABORT:
  return status;
}

// adapted from https://android.googlesource.com/platform/external/giflib/+/dc07290edccc2c3fc4062da835306f809cea1fdc/dgif_lib.c
// we got rid of unecessary stuff for our use case and reduce the processing
// to the first frame only which isn't possible using stock libgif functions
int DGifSlurp2(GifFileType *GifFile) {
  clock_t t = clock();
  size_t ImageSize;
  GifRecordType RecordType;
  SavedImage *sp;
  GifByteType *ExtData;
  int ExtFunction;
  GifFile->ExtensionBlocks = NULL;
  GifFile->ExtensionBlockCount = 0;
  do {
    if (DGifGetRecordType(GifFile, &RecordType) == GIF_ERROR) {
      return GIF_ERROR;
    }

    if (RecordType == IMAGE_DESC_RECORD_TYPE) {
      if (DGifGetImageDesc(GifFile) == GIF_ERROR) {
        return GIF_ERROR;
      }

      sp = &GifFile->SavedImages[GifFile->ImageCount - 1];
      // an empty or overflowing frame would make the raster allocation and read below wrong
      if (sp->ImageDesc.Width <= 0 || sp->ImageDesc.Height <= 0 || sp->ImageDesc.Width > (INT_MAX / sp->ImageDesc.Height)) {
        return GIF_ERROR;
      }
      ImageSize = sp->ImageDesc.Width * sp->ImageDesc.Height;
      // the frame size is attacker controlled and well-compressed pixels cost almost nothing
      // in the file: cap it like the screen before allocating its raster
      if (ImageSize > GIF_MAX_PIXELS || ImageSize > (SIZE_MAX / sizeof(GifPixelType))) {
        return GIF_ERROR;
      }
      sp->RasterBits = (unsigned char *)reallocarray(NULL, ImageSize, sizeof(GifPixelType));
      if (sp->RasterBits == NULL) {
        return GIF_ERROR;
      }
      if (DGifGetLine(GifFile, sp->RasterBits, ImageSize) == GIF_ERROR) {
        return GIF_ERROR;
      }
      return GIF_OK;
    } else if (RecordType == EXTENSION_RECORD_TYPE) {
      if (DGifGetExtension(GifFile, &ExtFunction, &ExtData) == GIF_ERROR) {
        return GIF_ERROR;
      }
      while (ExtData != NULL) {
        if (DGifGetExtensionNext(GifFile, &ExtData) == GIF_ERROR) {
          return GIF_ERROR;
        }
      }
    }
  } while (RecordType != TERMINATE_RECORD_TYPE);

  return GIF_OK;
}


// adapted from: https://android.googlesource.com/platform/external/giflib/+/dc07290edccc2c3fc4062da835306f809cea1fdc/dgif_lib.c#626
// as we don't want libgif to manage the lifecycle of the file descriptor, in our case
// this is the responsibility of the downstream program, that's why we've recopied it here
// a commented the fclose call
int DGifCloseFile2(GifFileType *GifFile, int *ErrorCode)
{
  GifFilePrivateType *Private;
  if (GifFile == NULL || GifFile->Private == NULL) {
    return GIF_ERROR;
  }
  if (GifFile->Image.ColorMap) {
    GifFreeMapObject(GifFile->Image.ColorMap);
    GifFile->Image.ColorMap = NULL;
  }
  if (GifFile->SColorMap) {
    GifFreeMapObject(GifFile->SColorMap);
    GifFile->SColorMap = NULL;
  }
  if (GifFile->SavedImages) {
    GifFreeSavedImages(GifFile);
    GifFile->SavedImages = NULL;
  }
  GifFreeExtensions(&GifFile->ExtensionBlockCount, &GifFile->ExtensionBlocks);
  Private = (GifFilePrivateType *) GifFile->Private;
  if (!IS_READABLE(Private)) {
    if (ErrorCode != NULL) {
      *ErrorCode = D_GIF_ERR_NOT_READABLE;
    }
	free((char *)GifFile->Private);
	free(GifFile);
    return GIF_ERROR;
  }
  if (Private->File /*&& (fclose(Private->File) != 0)*/) {
	if (ErrorCode != NULL) {
      *ErrorCode = D_GIF_ERR_CLOSE_FAILED;
    }
	free((char *)GifFile->Private);
	free(GifFile);
    return GIF_ERROR;
  }
  free((char *)GifFile->Private);
  free(GifFile);
  if (ErrorCode != NULL) {
	*ErrorCode = D_GIF_SUCCEEDED;
  }
  return GIF_OK;
}
