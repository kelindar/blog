---
title: "AI Memory Should Preserve Evidence, Not Conclusions"
author: "Roman Atachiants"
date: 2027-01-01T10:00:00+04:00
comments: true
draft: false
categories: [Opinion]
tags: [AI, Memory, Engineering]
excerpt: "What if the work we do at ingestion is better left until we actually have a question?"
cover:
  image: img/memo-benchmarks-single-packet.png
  relative: true
  hiddenInSingle: false
  alt: "Memo benchmark results with one evidence packet of 8, 16 or 32 KiB."
---

I've been building a small memory system called Memo over the past few days. I wanted to see how far I could get without using a generative model to process messages as they come in. Some of the early results made me question how much of the usual memory architecture we still need.

A few years ago, it made sense to run LLMs during ingestion. We could extract facts from conversations, structure the data or even build a knowledge graph. Models were less capable, and a compact set of facts was often easier for them to reason about.

I'm not convinced we need to start there anymore. Some of that complexity may be a legacy of the models we had when we began building these systems.

## Remember what was said

Let's say I tell an assistant that I'm thinking of moving to Lisbon. A month later I mention that we've decided on Madrid instead.

A fact extractor might initially write down that I'm planning to live in Lisbon. It might even drop the distinction between considering something and having decided it. If the assistant later reads that extracted fact without the original conversation, it has a problem.

The nice thing about building memory for computers is that we can keep the actual messages. We don't have to decide what they mean at the time we store them. The conversation is evidence of what was said, of course, not a guarantee that everything in it is true.

![Two memory pipelines. The first extracts facts before the question is known; the second stores the original messages and searches them when a question arrives.](img/memory-evidence.svg)

This is as much about system design as it is about AI. If I preserve the messages, I can change my retrieval algorithm, replace the embedding model and rebuild the index. If I only keep the extracted facts, there may be information I can never recover.

## Spend the effort on retrieval

I'm building Memo on top of [Table](https://github.com/kelindar/table), so conversations and reference material can live together in an S3-backed table. I don't need a separate database for the vector index.

What has worked quite well so far is combining BM25 and vector search. BM25 is good at finding a specific name or term. Embeddings help when someone has used different words to talk about the same thing. For instance, searching for an invoice might also find a message about a bill. Memo combines the rankings and returns the original messages.

![Example of hybrid search: a keyword match finds a message about invoices, a semantic match finds a message about bills, and the combined evidence includes both original messages.](img/hybrid-retrieval.svg)

Memo embeds sentences, groups related ones into chunks and derives a vector for the whole message. It stores an 8-bit message vector and 4-bit chunk vectors alongside the original text. Matryoshka embeddings let me use a shorter prefix of a vector, and quantization reduces its size further. To give an idea of scale, 512 float32 values occupy 2 KiB; at 4 bits per value, that's 256 bytes before metadata. I can afford multiple vectors for a long message without having to replace the text with a summary.

## What can we remember with 8 KiB?

I started with two memory benchmarks which ask questions about earlier conversations. Some questions need a single piece of information; others involve combining different sessions, reasoning about dates or noticing that a preference changed.

In the latest runs, the reader gets one packet of retrieved text, at most 8 KiB per question (roughly 2,000 tokens), including speaker names and dates. The question, instructions and generated notes are separate. The model can reason further about its notes, but only one call sees the original messages.

| Benchmark | Correct answers |
| --- | ---: |
| [LongMemEval-S](https://github.com/xiaowu0162/LongMemEval) | 454 / 500 (90.8%) |
| [LoCoMo](https://github.com/snap-research/LoCoMo), overall (text only) | 1,596 / 1,986 (80.4%) |
| LoCoMo, excluding adversarial questions | 1,204 / 1,540 (78.2%) |

In an earlier experiment, the reader could get more than one packet and answered 453 of the 500 LongMemEval-S questions correctly (90.6%). The new reader gets 454 right with just one packet. I also ran the benchmarks with 16 and 32 KiB of evidence; the [full results and methodology](https://github.com/kelindar/memo/blob/674b25d172b8d4660b570f286b205eaced4a0ed08f774e98501a2a0902bc823b/bench/README.md#full-results) are available in the repository.

## Memory isn't just conversation history

A support agent needs a slightly different sort of memory. It has to remember what a customer said, but it also needs to know what the product does and whether someone approved an exception for that customer.

For example, suppose someone asks whether they can recover a folder they deleted 46 days ago. The manual says deleted files are kept for 30 days. A support note might say that restoring this particular folder from a backup was already approved. A useful answer needs all three pieces of evidence, not just the manual.

![Illustrative support architecture: customer history, product manuals and approved exceptions enter one S3-backed Table. Hybrid search selects original passages for a reader to reason over.](img/mixed-evidence.svg)

In Memo, I store all three kinds of data in one bank per account. When a question comes in, the same search retrieves messages and passages from documents. It can include nearby conversation turns or merge overlapping passages from a manual before sending the evidence to the model.

[SupportBench](https://github.com/hindsightai/hindsight-datasets) tests this sort of question with customer conversations, product documentation and approved exceptions. Here's how my results changed across different versions of the system:

| Setup | Correct answers |
| --- | ---: |
| Generic reader, original question | 66 / 114 (57.9%) |
| Extra searches, support-specific reader | 95 / 114 (83.3%) |
| One bank, one query, improved reader | 100 / 114 (87.7%) |

The last run used one query and an 8,000-token evidence limit. I also changed the reader, so I wouldn't attribute the improvement to the single bank alone. What I find interesting is that the original text is still enough to answer most of these questions, without extracting facts at ingestion.

## What happens with much longer histories?

I've also tried [REALTALK](https://arxiv.org/abs/2502.13270), which uses real conversations, and BEAM, which tests memory over histories of up to 10 million tokens.

| Benchmark | 8 KiB | 32 KiB |
| --- | ---: | ---: |
| REALTALK (728 questions) | 67.4% | 69.9% |
| BEAM 1M (700 questions) | 58.8% | 65.3% |
| BEAM 10M (200 questions) | 44.1% | 56.2% |

These are average graded scores, not percentages of questions answered correctly. On the longest histories, giving the reader four times the evidence budget helped quite a bit. The 8 KiB result tells me there's still work to be done on finding and packing the right passages.

There are two retrieval-only tests in the chart as well. Memo passed 74 of 89 PrecisionMemBench cases, which check whether recall finds relevant records without bringing back unrelated ones. On XQuAD, 99.5% of cross-language searches found the matching paragraph in the first ten results. Neither score measures the quality of an answer.

I'm using 512-dimensional Qwen3 embeddings and Luna Flex for reading and grading answers. All the results above use embedding-only ingestion. I reran the full conversation benchmarks with the new reader. I've used these datasets to develop Memo, so I'd still like to see how it does on questions I haven't used for tuning. What surprised me was how far I got in just a few days.

In a small local performance test, recording ran at about 10,400 messages per second and retrieval took 1.5 ms (median). This used 419 messages, precomputed embeddings and mock S3, so it excludes model calls and real storage latency.

I did try adding LLM-generated hints to the text before embedding it, to see if it would resolve ambiguous references. I still stored the original messages verbatim. With the same reader and 8 KiB limit, the LoCoMo experiment answered 1,548 questions correctly instead of 1,553. It found slightly more of the labelled evidence, but answer quality didn't improve. Five questions out of almost 2,000 isn't a conclusive difference. Given the additional cost at ingestion, I don't see much reason to keep that step by default.

## What about dreaming?

Anthropic recently wrote an [article](https://www.anthropic.com/research/components-of-agent-memory) about using background computation to reorganize an agent's memory. In one experiment, a wiki combined with search improved the score on an internal document task from 53% to 61%, saving about 20,000 tokens per question. Building and maintaining that wiki took computation of its own. In another experiment, the wiki grew larger than the documents it was supposed to organize.

I can see the appeal, especially for an agent that needs to learn a strategy over time. What I'm less sure about is making generated notes the primary representation of memory. A model looking back at yesterday's conversation still doesn't necessarily know what will matter tomorrow.

The original [LongMemEval paper](https://arxiv.org/html/2410.10813v1#S5.SS2) makes an interesting distinction. Replacing the original text with extracted facts generally hurt answer quality, with an exception for reasoning across sessions. Adding extracted facts to the search index, on the other hand, could help. I think there's an important difference between using a fact to find a message and using it instead of the message.

## A graph when we need one

One idea I want to try in Memo is building a knowledge graph at question time. Say we retrieve the two messages about Lisbon and Madrid from earlier. We can construct relationships from those messages, with the dates and the original statements still attached. The graph only has to make sense for the question we're trying to answer.

![Proposed query-time graph: the original Lisbon message records a consideration, while the later Madrid message records a decision. A temporary graph preserves both relationships and their dates to answer the question.](img/query-time-graph.svg)

I haven't tested this yet. For questions we ask repeatedly, a precomputed graph might be cheaper. And if retrieval misses a crucial message, building a graph of what remains won't fix it.

## Some parting thoughts

I've designed Memo around the original messages, including who said what and when. Embeddings can be rebuilt as better models become available. Summaries or graphs can be added later if I find a good reason to use them. I don't want recording a message to depend on a generative model interpreting it correctly.

I've spent time looking at the questions the system got wrong. Did we retrieve the right messages? Did we fit the relevant parts into the context? Did the model have the evidence and still arrive at the wrong answer? These are different problems. I saw all three in the SupportBench audit: a missing workflow-log page, a retrieved excerpt cut before the permission list, and a reader that missed a 35% storage overhead stated in its evidence. A better reader can help the last case without touching the memory store.

For the graph experiment, I want to compare against the ordinary reader on questions I haven't used for development. Given the same initial evidence, does the graph help enough to justify the extra time and cost?

I don't mind an agent keeping notes about what it has learned. I just don't want those notes to replace its history. Humans have to compress and reconstruct their memories, and can end up remembering something that never quite happened. Computers can keep the actual record. I'd rather take advantage of that and leave the interpretation until we have a question.
